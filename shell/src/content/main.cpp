// nexiq-content: draws what plays into buffers it shares with the shell
// (ADR 0025). The shell starts it with one end of a socket, composites its
// frames, and starts it again if it stops.

#include <fcntl.h>
#include <poll.h>
#include <sys/mman.h>
#include <unistd.h>

#include <csignal>
#include <cstdio>
#include <fstream>
#include <string>
#include <string_view>

#include "app/content.h"
#include "content/identity.h"
#include "core/assets.h"
#include "daemon/client.h"
#include "daemon/fake.h"
#include "media/images.h"
#include "motion/animator.h"
#include "platform/display.h"
#include "render/background.h"
#include "render/dmabuf.h"
#include "render/target.h"
#include "surface/channel.h"
#include "surface/shm.h"
#include "ui/compositor.h"

#if defined(NEXIQ_DRM)
#include <gbm.h>
#endif

namespace {

using namespace nexiq;
using Clock = std::chrono::steady_clock;

volatile std::sig_atomic_t stopping = 0;

// One buffer the shell can show: shared memory, or a GPU buffer drawn into
// directly.
struct Buffer {
  int fd = -1;
  uint32_t stride = 0;
  void* pixels = nullptr;
  size_t length = 0;
  std::shared_ptr<Texture> texture;  // dmabuf: what we draw into
  GLuint framebuffer = 0;
  bool free = true;
#if defined(NEXIQ_DRM)
  gbm_bo* bo = nullptr;
#endif

  ~Buffer() {
    if (framebuffer) glDeleteFramebuffers(1, &framebuffer);
    texture.reset();
#if defined(NEXIQ_DRM)
    if (bo) gbm_bo_destroy(bo);
#endif
    if (pixels) munmap(pixels, length);
    if (fd >= 0) close(fd);
  }
};

struct Buffers {
  surface::Memory memory = surface::Memory::shm;
  std::vector<std::unique_ptr<Buffer>> list;
#if defined(NEXIQ_DRM)
  gbm_device* gbm = nullptr;
  int render_fd = -1;
#endif
};

#if defined(NEXIQ_DRM)
bool make_gpu_buffers(Buffers& out, Size size, int count) {
  if (out.render_fd < 0) out.render_fd = open("/dev/dri/renderD128", O_RDWR | O_CLOEXEC);
  if (out.render_fd < 0) return false;
  if (!out.gbm) out.gbm = gbm_create_device(out.render_fd);
  if (!out.gbm) return false;
  for (int i = 0; i < count; ++i) {
    auto b = std::make_unique<Buffer>();
    b->bo = gbm_bo_create(out.gbm, static_cast<uint32_t>(size.width), static_cast<uint32_t>(size.height),
                          GBM_FORMAT_ABGR8888, GBM_BO_USE_RENDERING | GBM_BO_USE_LINEAR);
    if (!b->bo) return false;
    b->fd = gbm_bo_get_fd(b->bo);
    b->stride = gbm_bo_get_stride(b->bo);
    b->texture = import_dmabuf(b->fd, size, fourcc('A', 'B', '2', '4'), b->stride, 0, 0);
    if (!b->texture) return false;
    glGenFramebuffers(1, &b->framebuffer);
    glBindFramebuffer(GL_FRAMEBUFFER, b->framebuffer);
    glFramebufferTexture2D(GL_FRAMEBUFFER, GL_COLOR_ATTACHMENT0, GL_TEXTURE_2D, b->texture->id(), 0);
    if (glCheckFramebufferStatus(GL_FRAMEBUFFER) != GL_FRAMEBUFFER_COMPLETE) return false;
    out.list.push_back(std::move(b));
  }
  out.memory = surface::Memory::dmabuf;
  return true;
}
#endif

void make_shared_buffers(Buffers& out, Size size, int count) {
  for (int i = 0; i < count; ++i) {
    auto b = std::make_unique<Buffer>();
    b->fd = memfd_create("nexiq-content", MFD_CLOEXEC | MFD_ALLOW_SEALING);
    b->stride = static_cast<uint32_t>(size.width) * 4;
    b->length = static_cast<size_t>(b->stride) * static_cast<size_t>(size.height);
    if (b->fd < 0 || ftruncate(b->fd, static_cast<off_t>(b->length)) != 0 ||
        !surface::seal_shared_buffer(b->fd))
      return;
    b->pixels = mmap(nullptr, b->length, PROT_READ | PROT_WRITE, MAP_SHARED, b->fd, 0);
    if (b->pixels == MAP_FAILED) {
      b->pixels = nullptr;
      return;
    }
    out.list.push_back(std::move(b));
  }
  out.memory = surface::Memory::shm;
}

// Buffers for this size, announced to the shell.
void allocate(Buffers& buffers, Size size, surface::Channel& channel) {
  buffers.list.clear();
  constexpr int count = 3;
  bool gpu = false;
#if defined(NEXIQ_DRM)
  gpu = make_gpu_buffers(buffers, size, count);
  if (!gpu) buffers.list.clear();
#endif
  if (!gpu) make_shared_buffers(buffers, size, count);
  surface::Buffers message{.memory = buffers.memory,
                           .width = static_cast<uint32_t>(size.width),
                           .height = static_cast<uint32_t>(size.height),
                           .fourcc = fourcc('A', 'B', '2', '4'),
                           .modifier = 0,
                           .count = static_cast<uint32_t>(buffers.list.size())};
  std::vector<int> fds;
  for (size_t i = 0; i < buffers.list.size(); ++i) {
    message.stride[i] = buffers.list[i]->stride;
    fds.push_back(buffers.list[i]->fd);
  }
  channel.send(message, fds);
}

int run(int argc, char** argv) {
  int fd = -1;
  std::string daemon_url = "http://127.0.0.1:8090";
  std::string fake;
  std::string output;
  bool output_only = false;
  for (int i = 1; i + 1 < argc; i += 2) {
    const std::string_view arg = argv[i];
    if (arg == "--surface-fd") fd = std::atoi(argv[i + 1]);
    if (arg == "--daemon") daemon_url = argv[i + 1];
    if (arg == "--fake-daemon") fake = argv[i + 1];
    if (arg == "--output") output = argv[i + 1];
    if (arg == "--output-only") output_only = std::string_view(argv[i + 1]) == "1";
  }
  if (fd < 0) {
    std::fputs("usage: nexiq-content --surface-fd N [--daemon url | --fake-daemon state.json]\n", stderr);
    return 2;
  }
  fcntl(fd, F_SETFD, FD_CLOEXEC);
  surface::Channel channel(fd);

  // The size comes first.
  Size size;
  while (!stopping && size.width == 0) {
    pollfd p{fd, POLLIN, 0};
    ::poll(&p, 1, 100);
    if (channel.closed()) return 0;
    while (auto r = channel.receive()) {
      for (const int f : r->fds) close(f);
      if (const auto* c = std::get_if<surface::Configure>(&r->message)) {
        size = {static_cast<int>(c->width), static_cast<int>(c->height)};
      }
    }
  }
  if (stopping) return 0;

  auto display = open_display(Backend::headless, size);
  Fonts fonts(assets_dir());
  Images images(96u << 20);
  Icons icons(assets_dir() / "icons");
  Animator animator;
  Background background;
  Layer root("content");
  root.set_content([&](Painter& painter, Vec2) { background.draw(painter.pixels()); });
  Layer& stage = root.add("stage");
  std::unique_ptr<DaemonClient> daemon;
  std::unique_ptr<FakeDaemon> fake_daemon;
  if (!fake.empty()) {
    std::ifstream in(fake);
    fake_daemon = std::make_unique<FakeDaemon>(Json::parse(in));
  } else if (daemon_url != "none") {
    daemon = std::make_unique<DaemonClient>(daemon_url);
  }
  DaemonActions* actions = daemon ? static_cast<DaemonActions*>(daemon.get()) : fake_daemon.get();
  ContentApp app(stage, fonts, images, icons, animator, actions);

  auto compositor = std::make_unique<Compositor>();
  Target scratch;
  Buffers buffers;
  allocate(buffers, size, channel);
  uint64_t frame = 0;

  while (!stopping && !channel.closed()) {
    while (auto r = channel.receive()) {
      for (const int f : r->fds) close(f);
      if (const auto* c = std::get_if<surface::Configure>(&r->message)) {
        const Size next{static_cast<int>(c->width), static_cast<int>(c->height)};
        if (next.width != size.width || next.height != size.height) {
          size = next;
          allocate(buffers, size, channel);
          root.invalidate();
        }
      } else if (const auto* release = std::get_if<surface::Release>(&r->message)) {
        if (release->index < buffers.list.size()) buffers.list[release->index]->free = true;
      } else if (const auto* press = std::get_if<surface::Press>(&r->message)) {
        app.press(press->key);
      }
    }
    const auto now = Clock::now();
    if (daemon || fake_daemon) {
      auto news = daemon ? daemon->take() : fake_daemon->take();
      if (news.program) select_output(*news.program, output, !output_only);
      app.news(news, now);
    }
    const float density = static_cast<float>(size.height) / Compositor::design_height;
    const Vec2 design{static_cast<float>(size.width) / density, Compositor::design_height};
    root.set_frame({0, 0, design.x, design.y});
    stage.set_frame({0, 0, design.x, design.y});
    app.resize(design, density);
    animator.tick(now);
    images.upload(2u << 20);
    app.update(now);

    Buffer* target = nullptr;
    for (auto& b : buffers.list) {
      if (b->free) {
        target = b.get();
        break;
      }
    }
    if (!target || (!root.needs_frame() && frame > 0) || !app.complete()) {
      pollfd p{fd, POLLIN, 0};
      ::poll(&p, 1, 8);
      continue;
    }
    if (buffers.memory == surface::Memory::dmabuf) {
      compositor->draw(root, size, target->framebuffer);
      glFinish();
    } else {
      scratch.begin(size);
      compositor->draw(root, size, scratch.framebuffer());
      glPixelStorei(GL_PACK_ALIGNMENT, 4);
      glReadPixels(0, 0, size.width, size.height, GL_RGBA, GL_UNSIGNED_BYTE, target->pixels);
    }
    target->free = false;
    uint32_t at = 0;
    for (uint32_t i = 0; i < buffers.list.size(); ++i) {
      if (buffers.list[i].get() == target) at = i;
    }
    channel.send(surface::Present{at, ++frame});
  }
  buffers.list.clear();
  compositor.reset();
  return 0;
}

}  // namespace

int main(int argc, char** argv) {
  if (!nexiq::adopt_content_identity()) {
    std::fputs("nexiq-content: cannot enter the content account\n", stderr);
    return 1;
  }
  std::signal(SIGTERM, [](int) { stopping = 1; });
  std::signal(SIGINT, [](int) { stopping = 1; });
  try {
    return run(argc, argv);
  } catch (const std::exception& error) {
    std::fprintf(stderr, "nexiq-content: %s\n", error.what());
    return 1;
  }
}

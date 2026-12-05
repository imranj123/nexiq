#include <gtest/gtest.h>

#include "surface/protocol.h"

#if defined(NEXIQ_HEADLESS)
#include <fcntl.h>
#include <signal.h>
#include <sys/mman.h>
#include <unistd.h>

#include <thread>

#include "platform/display.h"
#include "surface/channel.h"
#include "surface/remote.h"
#include "surface/shm.h"
#endif

namespace nexiq {
namespace {

using namespace surface;

TEST(SurfaceProtocol, EveryMessageRoundTrips) {
  Buffers b{.memory = Memory::dmabuf,
            .width = 1920,
            .height = 1080,
            .fourcc = 0x34324241,
            .modifier = 7,
            .count = 2};
  b.stride[0] = b.stride[1] = 7680;
  b.offset[1] = 64;
  const auto back = std::get<Buffers>(*decode(encode(b)));
  EXPECT_EQ(back.width, 1920u);
  EXPECT_EQ(back.modifier, 7u);
  EXPECT_EQ(back.offset[1], 64u);
  EXPECT_EQ(std::get<Present>(*decode(encode(Present{2, 99}))).frame, 99u);
  EXPECT_EQ(std::get<Release>(*decode(encode(Release{1}))).index, 1u);
  EXPECT_FALSE(std::get<Configure>(*decode(encode(Configure{1280, 720, false}))).visible);
  EXPECT_EQ(std::get<Press>(*decode(encode(Press{Key::back}))).key, Key::back);
}

TEST(SurfaceProtocol, AnythingMalformedIsDropped) {
  EXPECT_FALSE(decode({}));
  auto present = encode(Present{1, 2});
  present.pop_back();
  EXPECT_FALSE(decode(present)) << "short";
  present = encode(Present{1, 2});
  present.push_back(0);
  EXPECT_FALSE(decode(present)) << "long";
  auto wrong_version = encode(Release{0});
  wrong_version[2] = 9;
  EXPECT_FALSE(decode(wrong_version));
  EXPECT_FALSE(decode(encode(Present{max_buffers, 1}))) << "no such buffer";
  Buffers too_many{.memory = Memory::shm, .width = 10, .height = 10, .count = 5};
  EXPECT_FALSE(decode(encode(too_many)));
  Buffers thin{.memory = Memory::shm, .width = 100, .height = 10, .count = 1};
  thin.stride[0] = 100;
  EXPECT_FALSE(decode(encode(thin))) << "stride narrower than a row";
  auto key = encode(Press{Key::up});
  key.back() = 200;
  EXPECT_FALSE(decode(key));
}

TEST(SurfaceProtocol, RandomBytesNeverCrash) {
  uint32_t seed = 12345;
  for (int i = 0; i < 20000; ++i) {
    std::vector<uint8_t> bytes(static_cast<size_t>(seed % 80));
    for (auto& b : bytes) {
      seed = seed * 1664525u + 1013904223u;
      b = static_cast<uint8_t>(seed >> 24);
    }
    if (bytes.size() >= 4) bytes[2] = 1, bytes[3] = 0;
    (void)decode(bytes);
  }
}

#if defined(NEXIQ_HEADLESS)
TEST(SurfaceChannel, MessagesCarryFileDescriptors) {
  auto [a, b] = Channel::pair();
  Channel left(a), right(b);
  int pipes[2];
  ASSERT_EQ(pipe(pipes), 0);
  ASSERT_TRUE(left.send(Present{1, 5}, {pipes[0]}));
  close(pipes[0]);
  const auto got = right.receive();
  ASSERT_TRUE(got);
  EXPECT_EQ(std::get<Present>(got->message).frame, 5u);
  ASSERT_EQ(got->fds.size(), 1u);
  ASSERT_EQ(write(pipes[1], "x", 1), 1);
  char c = 0;
  EXPECT_EQ(read(got->fds[0], &c, 1), 1) << "the descriptor works on the other side";
  close(got->fds[0]);
  close(pipes[1]);
  EXPECT_FALSE(right.receive());
}

TEST(SurfaceChannel, OnlySealedAndLargeEnoughMemoryCanReachTheCompositor) {
  const int fd = memfd_create("surface-validation", MFD_CLOEXEC | MFD_ALLOW_SEALING);
  ASSERT_GE(fd, 0);
  ASSERT_EQ(ftruncate(fd, 4096), 0);
  EXPECT_FALSE(valid_shared_buffer(fd, 4096));
  ASSERT_TRUE(seal_shared_buffer(fd));
  EXPECT_TRUE(valid_shared_buffer(fd, 4096));
  const auto path = "/proc/self/fd/" + std::to_string(fd);
  const int write_only = open(path.c_str(), O_WRONLY | O_CLOEXEC);
  ASSERT_GE(write_only, 0);
  EXPECT_FALSE(valid_shared_buffer(write_only, 4096));
  close(write_only);
  EXPECT_FALSE(valid_shared_buffer(fd, 4097));
  EXPECT_FALSE(valid_shared_buffer(fd, 0));
  EXPECT_NE(ftruncate(fd, 0), 0);
  EXPECT_NE(ftruncate(fd, 8192), 0);
  close(fd);
}

TEST(RemoteContent, UnreadableReplacementKeepsTheLastFrameAndRestartsContent) {
  auto display = open_display(Backend::headless, {320, 180});
  RemoteContent remote(NEXIQ_INVALID_CONTENT_BINARY, {});
  const auto wait = [&](auto predicate) {
    const auto end = RemoteContent::Clock::now() + std::chrono::seconds(20);
    while (RemoteContent::Clock::now() < end) {
      remote.update({320, 180}, RemoteContent::Clock::now());
      if (predicate()) return true;
      std::this_thread::sleep_for(std::chrono::milliseconds(5));
    }
    return false;
  };
  ASSERT_TRUE(wait([&] { return remote.frame() != nullptr; }));
  const auto previous = remote.frame();
  remote.press(Key::select);
  ASSERT_TRUE(wait([&] { return remote.restarting(); }));
  EXPECT_EQ(remote.frame(), previous);
  ASSERT_TRUE(wait([&] { return remote.starts() == 2 && !remote.restarting(); }));
  EXPECT_NE(remote.frame(), previous);
}

TEST(RemoteContent, ASecondaryCrashAndRetirementDoNotReplaceThePrimaryFrame) {
  auto display = open_display(Backend::headless, {16, 16});
  const std::string fixture =
      std::string(NEXIQ_ASSET_DIR) + "/../../protocol/player-fixtures/state-full.json";
  RemoteContent remote(NEXIQ_CONTENT_BINARY, {"--fake-daemon", fixture});
  RemoteContent primary(NEXIQ_CONTENT_BINARY, {"--fake-daemon", fixture});
  const auto frame_within = [&](std::chrono::seconds limit) {
    const auto end = RemoteContent::Clock::now() + limit;
    while (RemoteContent::Clock::now() < end) {
      const auto now = RemoteContent::Clock::now();
      remote.update({320, 180}, now);
      primary.update({400, 225}, now);
      if (remote.frame() && primary.frame()) return true;
      std::this_thread::sleep_for(std::chrono::milliseconds(10));
    }
    return false;
  };
  ASSERT_TRUE(frame_within(std::chrono::seconds(20))) << "the first frame";
  ASSERT_TRUE(remote.frame());
  ASSERT_TRUE(primary.frame());
  const auto primary_pid = primary.pid();
  EXPECT_EQ(primary.frame()->size().width, 400);
  EXPECT_EQ(remote.frame()->size().width, 320);
  EXPECT_FALSE(remote.restarting());
  EXPECT_EQ(remote.starts(), 1);

  ASSERT_GT(remote.pid(), 0);
  ASSERT_EQ(kill(remote.pid(), SIGKILL), 0);
  bool said = false;
  const auto end = RemoteContent::Clock::now() + std::chrono::seconds(20);
  bool back = false;
  while (!back && RemoteContent::Clock::now() < end) {
    const auto now = RemoteContent::Clock::now();
    back = remote.update({320, 180}, now);
    primary.update({400, 225}, now);
    said = said || remote.restarting();
    std::this_thread::sleep_for(std::chrono::milliseconds(10));
  }
  EXPECT_TRUE(said) << "Restarting content shows while it comes back";
  EXPECT_TRUE(back);
  EXPECT_EQ(remote.starts(), 2);
  EXPECT_FALSE(remote.restarting());
  remote.retire(RemoteContent::Clock::now());
  EXPECT_FALSE(remote.frame());
  const auto retire_until = RemoteContent::Clock::now() + std::chrono::seconds(2);
  while (!remote.reap(RemoteContent::Clock::now()) && RemoteContent::Clock::now() < retire_until) {
    primary.update({400, 225}, RemoteContent::Clock::now());
    std::this_thread::sleep_for(std::chrono::milliseconds(5));
  }
  EXPECT_EQ(remote.pid(), -1);
  EXPECT_EQ(primary.pid(), primary_pid);
  EXPECT_EQ(primary.starts(), 1);
  EXPECT_FALSE(primary.restarting());
  EXPECT_TRUE(primary.frame());
}
#endif

}  // namespace
}  // namespace nexiq

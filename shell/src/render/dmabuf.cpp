#include "render/dmabuf.h"

#if defined(NEXIQ_EGL)
#include <EGL/egl.h>
#include <EGL/eglext.h>
#include <GLES2/gl2ext.h>
#endif

namespace nexiq {

#if defined(NEXIQ_EGL)
namespace {

class Imported final : public Texture {
 public:
  Imported(Size size, EGLDisplay display, EGLImageKHR image, PFNEGLDESTROYIMAGEKHRPROC destroy)
      : Texture(size, storage::none), display_(display), image_(image), destroy_(destroy) {}
  ~Imported() override { destroy_(display_, image_); }

 private:
  EGLDisplay display_;
  EGLImageKHR image_;
  PFNEGLDESTROYIMAGEKHRPROC destroy_;
};

}  // namespace

std::shared_ptr<Texture> import_dmabuf(int fd, Size size, uint32_t format, uint32_t stride, uint32_t offset,
                                       uint64_t modifier) {
  static const auto create =
      reinterpret_cast<PFNEGLCREATEIMAGEKHRPROC>(eglGetProcAddress("eglCreateImageKHR"));
  static const auto destroy =
      reinterpret_cast<PFNEGLDESTROYIMAGEKHRPROC>(eglGetProcAddress("eglDestroyImageKHR"));
  static const auto target = reinterpret_cast<PFNGLEGLIMAGETARGETTEXTURE2DOESPROC>(
      eglGetProcAddress("glEGLImageTargetTexture2DOES"));
  const EGLDisplay display = eglGetCurrentDisplay();
  if (display == EGL_NO_DISPLAY || !create || !destroy || !target) return nullptr;
  std::vector<EGLint> attributes{EGL_WIDTH,
                                 size.width,
                                 EGL_HEIGHT,
                                 size.height,
                                 EGL_LINUX_DRM_FOURCC_EXT,
                                 static_cast<EGLint>(format),
                                 EGL_DMA_BUF_PLANE0_FD_EXT,
                                 fd,
                                 EGL_DMA_BUF_PLANE0_OFFSET_EXT,
                                 static_cast<EGLint>(offset),
                                 EGL_DMA_BUF_PLANE0_PITCH_EXT,
                                 static_cast<EGLint>(stride)};
  // 0x00ffffffffffffff is DRM_FORMAT_MOD_INVALID: the buffer's own layout.
  if (modifier != 0x00ffffffffffffffULL) {
    attributes.insert(attributes.end(),
                      {EGL_DMA_BUF_PLANE0_MODIFIER_LO_EXT, static_cast<EGLint>(modifier & 0xffffffff),
                       EGL_DMA_BUF_PLANE0_MODIFIER_HI_EXT, static_cast<EGLint>(modifier >> 32)});
  }
  attributes.push_back(EGL_NONE);
  EGLImageKHR image = create(display, EGL_NO_CONTEXT, EGL_LINUX_DMA_BUF_EXT, nullptr, attributes.data());
  if (image == EGL_NO_IMAGE_KHR) return nullptr;
  auto texture = std::make_shared<Imported>(size, display, image, destroy);
  glBindTexture(GL_TEXTURE_2D, texture->id());
  target(GL_TEXTURE_2D, image);
  return texture;
}
#else
std::shared_ptr<Texture> import_dmabuf(int, Size, uint32_t, uint32_t, uint32_t, uint64_t) { return nullptr; }
#endif

}  // namespace nexiq

#pragma once

#include <string_view>

#include "render/gl.h"

namespace nexiq {

// Shaders are written in GLSL ES 1.00. On desktop GL (developers' Macs) the
// same source compiles as GLSL 1.20 behind a small prelude. Vertex shaders run
// at highp; fragment shaders default to mediump, and HIGHP marks the values
// (positions, texture coordinates) that need more.
class Program {
 public:
  Program(std::string_view vertex, std::string_view fragment);
  ~Program();
  Program(const Program&) = delete;
  Program& operator=(const Program&) = delete;

  GLuint id() const { return id_; }
  GLint uniform(const char* name) const;
  GLint attribute(const char* name) const;

 private:
  GLuint id_ = 0;
};

}  // namespace nexiq

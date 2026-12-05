#include "render/shader.h"

#include <stdexcept>
#include <string>

namespace nexiq {
namespace {

#if defined(__APPLE__)
constexpr std::string_view prelude =
    "#version 120\n#define lowp\n#define mediump\n#define highp\n#define HIGHP\n";
constexpr std::string_view fragment_prelude = "";
#else
constexpr std::string_view prelude = "#version 100\n";
constexpr std::string_view fragment_prelude =
    "precision mediump float;\n"
    "#ifdef GL_FRAGMENT_PRECISION_HIGH\n#define HIGHP highp\n#else\n#define HIGHP mediump\n#endif\n";
#endif

GLuint compile(GLenum type, std::string_view body) {
  const std::string source = std::string(prelude) +
                             std::string(type == GL_FRAGMENT_SHADER ? fragment_prelude : "") +
                             std::string(body);
  const char* text = source.c_str();
  const GLuint shader = glCreateShader(type);
  glShaderSource(shader, 1, &text, nullptr);
  glCompileShader(shader);
  GLint ok = 0;
  glGetShaderiv(shader, GL_COMPILE_STATUS, &ok);
  if (!ok) {
    char log[1024];
    glGetShaderInfoLog(shader, sizeof log, nullptr, log);
    glDeleteShader(shader);
    throw std::runtime_error(std::string("shader: ") + log);
  }
  return shader;
}

}  // namespace

Program::Program(std::string_view vertex, std::string_view fragment) {
  const GLuint vs = compile(GL_VERTEX_SHADER, vertex);
  const GLuint fs = compile(GL_FRAGMENT_SHADER, fragment);
  id_ = glCreateProgram();
  glAttachShader(id_, vs);
  glAttachShader(id_, fs);
  glLinkProgram(id_);
  glDeleteShader(vs);
  glDeleteShader(fs);
  GLint ok = 0;
  glGetProgramiv(id_, GL_LINK_STATUS, &ok);
  if (!ok) {
    char log[1024];
    glGetProgramInfoLog(id_, sizeof log, nullptr, log);
    glDeleteProgram(id_);
    throw std::runtime_error(std::string("program: ") + log);
  }
}

Program::~Program() { glDeleteProgram(id_); }

GLint Program::uniform(const char* name) const { return glGetUniformLocation(id_, name); }

GLint Program::attribute(const char* name) const { return glGetAttribLocation(id_, name); }

}  // namespace nexiq

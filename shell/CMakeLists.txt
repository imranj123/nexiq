cmake_minimum_required(VERSION 3.25)
project(nexiq_shell LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 20)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

if(CMAKE_SYSTEM_NAME STREQUAL "Linux")
  set(linux ON)
endif()

option(NEXIQ_DRM "Draw on the display through DRM/KMS (devices)" ${linux})
option(NEXIQ_WINDOW "Draw in a desktop window through SDL3 (developers)" ${APPLE})
option(NEXIQ_HEADLESS "Draw off screen through EGL surfaceless (tests, preview)" ${linux})
option(NEXIQ_TESTS "Build the tests" ON)
option(NEXIQ_SANITIZE "Build with ASan and UBSan" OFF)
option(NEXIQ_RHEA_SETTINGS "Prove hosted Rhea Settings (development; Pi 3 gate open)" OFF)

# Views are written with designated initialisers that leave most fields out.
add_compile_options(-Wall -Wextra -Wpedantic -Wshadow -Wconversion -Wno-sign-conversion -Wno-missing-field-initializers)
if(NEXIQ_SANITIZE)
  add_compile_options(-fsanitize=address,undefined -fno-omit-frame-pointer)
  add_compile_definitions(NEXIQ_SANITIZED=1)
  add_link_options(-fsanitize=address,undefined)
endif()

find_package(PkgConfig REQUIRED)

if(NEXIQ_RHEA_SETTINGS)
  enable_language(C)
  set(RHEA_PLATFORM null CACHE STRING "" FORCE)
  foreach(feature BUILD_SHARED BUILD_EXAMPLES BUILD_TESTS BUILD_TOOLS BUILD_XMLC BUILD_WEB BACKEND_VULKAN FETCH_VULKAN_HEADERS)
    set(RHEA_${feature} OFF CACHE BOOL "" FORCE)
  endforeach()
  add_subdirectory(third_party/rhea EXCLUDE_FROM_ALL)
  # Rhea keeps its own warning policy; NEXIQ's conversion rules are C++ rules.
  target_compile_options(rhea PRIVATE -Wno-conversion)
endif()

add_library(nexiq_core STATIC
  src/core/boot_marks.cpp
  src/core/frame_clock.cpp
  src/core/frame_stats.cpp
  src/daemon/client.cpp
  src/daemon/fake.cpp
  src/daemon/models.cpp
  src/daemon/sse.cpp
  src/motion/animator.cpp
  src/motion/curve.cpp
  src/render/background.cpp
  src/render/painter.cpp
  src/render/shader.cpp
  src/render/target.cpp
  src/render/texture.cpp
  src/render/icons.cpp
  src/render/dmabuf.cpp
  src/surface/protocol.cpp
  src/media/images.cpp
  src/media/picture.cpp
  src/media/playlist.cpp
  src/text/text.cpp
  src/input/keys.cpp
  src/ui/compositor.cpp
  src/ui/console.cpp
  src/ui/focus.cpp
  src/ui/host.cpp
  src/ui/kit.cpp
  src/ui/theme.cpp
  third_party/qrcodegen/qrcodegen.cpp
  src/ui/layer.cpp
  src/ui/screens.cpp
  src/ui/view.cpp
  src/screens/all.cpp
  src/screens/boot.cpp
  src/screens/kit_sampler.cpp
  src/screens/sample.cpp
  src/screens/setup.cpp
  src/app/setup.cpp
  src/app/app.cpp
  src/app/content.cpp
  src/app/settings.cpp
  src/app/management.cpp
  src/app/update.cpp
  src/content/slides.cpp
  src/content/identity.cpp
  src/content/layout.cpp
  src/content/widgets.cpp
  src/content/menu_board.cpp
  src/content/faces.cpp
  src/content/weather.cpp
  src/screens/content.cpp
  src/screens/menu.cpp
  src/screens/faces.cpp
  src/screens/system.cpp
  src/preview/preview.cpp
  src/preview/session.cpp
  src/preview/http.cpp
  src/preview/api.cpp
  src/preview/mcp.cpp
  src/preview/live.cpp
  src/platform/display.cpp
)
set_property(DIRECTORY APPEND PROPERTY CMAKE_CONFIGURE_DEPENDS assets/theme.json)
file(READ "${CMAKE_CURRENT_SOURCE_DIR}/assets/theme.json" NEXIQ_DEFAULT_THEME)
configure_file(src/ui/theme_defaults.h.in generated/theme_defaults.h @ONLY)
target_include_directories(nexiq_core PUBLIC src PRIVATE "${CMAKE_CURRENT_BINARY_DIR}/generated")
target_include_directories(nexiq_core SYSTEM PRIVATE third_party/nanosvg third_party/qrcodegen)
set_source_files_properties(third_party/qrcodegen/qrcodegen.cpp PROPERTIES COMPILE_OPTIONS "-w")
set(NEXIQ_ASSET_DIR "${CMAKE_CURRENT_SOURCE_DIR}/assets" CACHE PATH "Where the shell finds its fonts and images")
target_compile_definitions(nexiq_core PUBLIC NEXIQ_ASSET_DIR="${NEXIQ_ASSET_DIR}")
# Sample product pictures for the menu fixtures; not installed, so absent on a device.
target_compile_definitions(nexiq_core PUBLIC NEXIQ_SAMPLE_DIR="${CMAKE_CURRENT_SOURCE_DIR}/tests/data")
pkg_check_modules(TEXT REQUIRED IMPORTED_TARGET freetype2 harfbuzz)
pkg_check_modules(IMAGES REQUIRED IMPORTED_TARGET libturbojpeg libpng libwebp lcms2)
find_package(Threads REQUIRED)
find_package(nlohmann_json 3 REQUIRED)
find_package(CURL REQUIRED)
target_link_libraries(nexiq_core PUBLIC CURL::libcurl)
target_link_libraries(nexiq_core PUBLIC nlohmann_json::nlohmann_json)
target_link_libraries(nexiq_core PUBLIC PkgConfig::TEXT PkgConfig::IMAGES Threads::Threads)
if(NEXIQ_RHEA_SETTINGS)
  target_sources(nexiq_core PRIVATE src/rhea/host.cpp src/rhea/settings.cpp)
  target_link_libraries(nexiq_core PUBLIC rhea::rhea)
  target_sources(nexiq_core PRIVATE src/screens/review.cpp)
  target_compile_definitions(nexiq_core PUBLIC NEXIQ_RHEA_SETTINGS)
  install(FILES third_party/rhea/LICENSE third_party/rhea/NOTICE third_party/rhea/THIRD_PARTY.md
    DESTINATION share/licenses/nexiq-shell/rhea)
  install(FILES third_party/rhea/third_party/stb/LICENSE
    DESTINATION share/licenses/nexiq-shell/rhea/stb)
  install(FILES third_party/rhea/third_party/roboto/LICENSE
    DESTINATION share/licenses/nexiq-shell/rhea/roboto)
  install(FILES third_party/rhea/third_party/roboto-mono/LICENSE
    DESTINATION share/licenses/nexiq-shell/rhea/roboto-mono)
endif()
install(DIRECTORY assets/ DESTINATION share/nexiq-shell PATTERN review EXCLUDE)
if(NEXIQ_RHEA_SETTINGS)
  install(DIRECTORY assets/review/ DESTINATION share/nexiq-shell/review)
endif()
file(GENERATE OUTPUT "${CMAKE_CURRENT_BINARY_DIR}/rhea-ui.env"
  CONTENT "NEXIQ_RHEA_SETTINGS=$<IF:$<BOOL:${NEXIQ_RHEA_SETTINGS}>,1,0>\n")
install(FILES "${CMAKE_CURRENT_BINARY_DIR}/rhea-ui.env" DESTINATION lib/nexiq)

if(APPLE)
  find_package(OpenGL REQUIRED)
  target_link_libraries(nexiq_core PUBLIC OpenGL::GL)
  target_compile_definitions(nexiq_core PUBLIC GL_SILENCE_DEPRECATION)
else()
  pkg_check_modules(GLES REQUIRED IMPORTED_TARGET glesv2)
  target_link_libraries(nexiq_core PUBLIC PkgConfig::GLES)
endif()

if(NEXIQ_DRM OR NEXIQ_HEADLESS)
  pkg_check_modules(EGL REQUIRED IMPORTED_TARGET egl)
  target_link_libraries(nexiq_core PUBLIC PkgConfig::EGL)
  # EGL images: video frames and nexiq-content's buffers without a copy.
  target_compile_definitions(nexiq_core PRIVATE NEXIQ_EGL)
endif()

if(NEXIQ_DRM)
  pkg_check_modules(DRM REQUIRED IMPORTED_TARGET libdrm gbm)
  target_sources(nexiq_core PRIVATE src/platform/drm_display.cpp src/input/evdev.cpp)
  target_link_libraries(nexiq_core PUBLIC PkgConfig::DRM)
  target_compile_definitions(nexiq_core PUBLIC NEXIQ_DRM)
endif()

if(NEXIQ_HEADLESS)
  target_sources(nexiq_core PRIVATE src/platform/headless_display.cpp src/surface/channel.cpp src/surface/remote.cpp src/surface/shm.cpp)
  target_compile_definitions(nexiq_core PUBLIC NEXIQ_HEADLESS)
endif()

if(NEXIQ_WINDOW)
  find_package(SDL3 REQUIRED CONFIG)
  target_sources(nexiq_core PRIVATE src/platform/window_display.cpp)
  target_link_libraries(nexiq_core PUBLIC SDL3::SDL3)
  target_compile_definitions(nexiq_core PUBLIC NEXIQ_WINDOW)
endif()

pkg_check_modules(GST IMPORTED_TARGET gstreamer-1.0 gstreamer-app-1.0 gstreamer-video-1.0 gstreamer-allocators-1.0)
if(GST_FOUND)
  target_sources(nexiq_core PRIVATE src/media/video.cpp)
  target_link_libraries(nexiq_core PUBLIC PkgConfig::GST)
  target_compile_definitions(nexiq_core PUBLIC NEXIQ_VIDEO)
endif()

add_executable(nexiq-shell src/main.cpp)
target_link_libraries(nexiq-shell PRIVATE nexiq_core)
install(TARGETS nexiq-shell RUNTIME DESTINATION bin)

# nexiq-content draws headless (EGL surfaceless) into buffers it shares.
if(NEXIQ_HEADLESS)
  add_executable(nexiq-content src/content/main.cpp)
  target_link_libraries(nexiq-content PRIVATE nexiq_core)
  install(TARGETS nexiq-content RUNTIME DESTINATION bin)
endif()

option(NEXIQ_PREVIEW "Build nexiq-preview (developers, agents, development images)" ON)
if(NEXIQ_PREVIEW AND (NEXIQ_HEADLESS OR NEXIQ_WINDOW))
  add_executable(nexiq-preview src/preview/main.cpp)
  target_link_libraries(nexiq-preview PRIVATE nexiq_core)
endif()

if(NEXIQ_TESTS)
  enable_testing()
  find_package(GTest REQUIRED)
  add_executable(nexiq_tests
    tests/focus_test.cpp
    tests/frame_stats_test.cpp
    tests/boot_marks_test.cpp
    tests/host_test.cpp
    tests/images_test.cpp
    tests/app_test.cpp
    tests/background_test.cpp
    tests/compositor_test.cpp
    tests/content_test.cpp
    tests/content_identity_test.cpp
    tests/daemon_test.cpp
    tests/frame_clock_test.cpp
    tests/layer_test.cpp
    tests/motion_test.cpp
    tests/playlist_test.cpp
    tests/preview_test.cpp
    tests/faces_test.cpp
    tests/menu_board_test.cpp
    tests/preview_api_test.cpp
    tests/settings_test.cpp
    tests/update_test.cpp
    tests/setup_test.cpp
    tests/surface_test.cpp
    tests/text_test.cpp
    tests/video_test.cpp
    tests/view_test.cpp
  )
  target_link_libraries(nexiq_tests PRIVATE nexiq_core GTest::gtest_main)
  if(NEXIQ_RHEA_SETTINGS)
    target_sources(nexiq_tests PRIVATE tests/rhea_test.cpp)
  endif()
  if(NEXIQ_HEADLESS)
    add_executable(nexiq-invalid-content tests/invalid_content.cpp)
    target_link_libraries(nexiq-invalid-content PRIVATE nexiq_core)
    add_dependencies(nexiq_tests nexiq-invalid-content)
    target_compile_definitions(nexiq_tests PRIVATE NEXIQ_INVALID_CONTENT_BINARY="$<TARGET_FILE:nexiq-invalid-content>")
  endif()
  if(TARGET nexiq-content)
    add_dependencies(nexiq_tests nexiq-content)
    target_compile_definitions(nexiq_tests PRIVATE NEXIQ_CONTENT_BINARY="$<TARGET_FILE:nexiq-content>")
  endif()
  include(GoogleTest)
  gtest_discover_tests(nexiq_tests)
endif()

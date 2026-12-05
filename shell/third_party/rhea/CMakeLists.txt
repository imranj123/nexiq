cmake_minimum_required(VERSION 3.16)

project(rhea VERSION 0.1.0 DESCRIPTION "Rhea - lightweight multithreaded GUI library in C" LANGUAGES C)

if(APPLE)
	# Cocoa is the native macOS window API; almost all Rhea code remains C.
	enable_language(OBJC)
	set(CMAKE_OBJC_STANDARD 11)
	set(CMAKE_OBJC_STANDARD_REQUIRED ON)
	add_compile_definitions(_DARWIN_C_SOURCE)
endif()

# ---------------------------------------------------------------------------
#  Options
# ---------------------------------------------------------------------------

# ON when Rhea is the project being built, OFF when it is added with add_subdirectory
if(CMAKE_SOURCE_DIR STREQUAL CMAKE_CURRENT_SOURCE_DIR)
	set(RHEA_IS_TOP_LEVEL ON)
else()
	set(RHEA_IS_TOP_LEVEL OFF)
endif()

option(RHEA_BUILD_SHARED "Build Rhea as a shared library (rhea.dll / librhea.so)" OFF)
option(RHEA_BUILD_EXAMPLES "Build the example programs" ${RHEA_IS_TOP_LEVEL})
option(RHEA_BUILD_TESTS "Build the tests and the benchmark" ${RHEA_IS_TOP_LEVEL})
option(RHEA_BUILD_TOOLS "Build the tools (the designer)" ${RHEA_IS_TOP_LEVEL})
option(RHEA_BUILD_XMLC "Build and install the host XML compiler" ON)
option(RHEA_BUILD_WEB "Compile the web pages (rhea_web.h: they drive an installed Chromium-based browser) into the library" ON)
option(RHEA_BACKEND_VULKAN "Compile the Vulkan backend" ON)
option(RHEA_WITH_STB_IMAGE "Decode PNG / JPEG / BMP / TGA textures with stb_image" ON)
option(RHEA_FETCH_VULKAN_HEADERS "Download the Vulkan headers when no Vulkan SDK is found" ON)
option(RHEA_REBUILD_SHADERS "Recompile the GLSL shaders (needs glslangValidator or glslc)" OFF)
option(RHEA_WARNINGS_AS_ERRORS "Treat compiler warnings as errors" OFF)
option(RHEA_MSVC_STATIC_RUNTIME "Visual C++: link the C runtime statically (/MT) instead of using its DLL (/MD)" OFF)
set(RHEA_PLATFORM "auto" CACHE STRING "Window system: auto, win32, x11, cocoa or null")
set_property(CACHE RHEA_PLATFORM PROPERTY STRINGS auto win32 x11 cocoa null)

if(RHEA_IS_TOP_LEVEL)
	# one folder for the programs and the DLL, so that a shared build runs in place
	if(NOT CMAKE_RUNTIME_OUTPUT_DIRECTORY)
		set(CMAKE_RUNTIME_OUTPUT_DIRECTORY "${CMAKE_BINARY_DIR}/bin")
	endif()
	# generators with a single configuration (Makefiles, Ninja): optimized by default
	get_property(RHEA_MULTI_CONFIG GLOBAL PROPERTY GENERATOR_IS_MULTI_CONFIG)
	if(NOT RHEA_MULTI_CONFIG AND NOT CMAKE_BUILD_TYPE)
		set(CMAKE_BUILD_TYPE "Release" CACHE STRING "Debug, Release, RelWithDebInfo or MinSizeRel" FORCE)
	endif()
	# Visual Studio: targets sorted in folders, F5 starts an example
	set_property(GLOBAL PROPERTY USE_FOLDERS ON)
	if(RHEA_BUILD_EXAMPLES)
		set_property(DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}" PROPERTY VS_STARTUP_PROJECT rhea_editor)
	endif()
endif()

if(MSVC AND RHEA_MSVC_STATIC_RUNTIME)
	# for a program that must run without the Visual C++ redistributable
	set(CMAKE_MSVC_RUNTIME_LIBRARY "MultiThreaded$<$<CONFIG:Debug>:Debug>")
endif()

list(APPEND CMAKE_MODULE_PATH "${CMAKE_CURRENT_SOURCE_DIR}/cmake")
include(RheaCompilerOptions)

# ---------------------------------------------------------------------------
#  Window system
# ---------------------------------------------------------------------------

if(RHEA_PLATFORM STREQUAL "auto")
	if(WIN32)
		set(RHEA_PLATFORM_SELECTED "win32")
	elseif(APPLE)
		set(RHEA_PLATFORM_SELECTED "cocoa")
	elseif(UNIX)
		set(RHEA_PLATFORM_SELECTED "x11")
	else()
		set(RHEA_PLATFORM_SELECTED "null")
		message(WARNING "Rhea: no native window system is implemented for this OS: building the headless (null) platform only.")
	endif()
else()
	set(RHEA_PLATFORM_SELECTED "${RHEA_PLATFORM}")
endif()

# ---------------------------------------------------------------------------
#  Sources
# ---------------------------------------------------------------------------

set(RHEA_PUBLIC_HEADERS
	include/Rhea.h
	include/rhea/rhea_core.h
	include/rhea/rhea_window.h
	include/rhea/rhea_style.h
	include/rhea/rhea_resources.h
	include/rhea/rhea_widget.h
	include/rhea/rhea_layout.h
	include/rhea/rhea_controls.h
	include/rhea/rhea_text_editor.h
	include/rhea/rhea_shell.h
	include/rhea/rhea_dialogs.h
	include/rhea/rhea_viewport.h
	include/rhea/rhea_draw.h
	include/rhea/rhea_xml.h
	include/rhea/rhea_locale.h
	include/rhea/rhea_accessibility.h
	include/rhea/rhea_backend.h
	include/rhea/rhea_vulkan.h
)

set(RHEA_CORE_SOURCES
	src/core/base.h
	src/core/context.c
	src/core/locale.c
	src/core/accessibility.c
	src/core/context.h
	src/core/error.c
	src/core/file.c
	src/core/handle.c
	src/core/handle.h
	src/core/heap.c
	src/core/fs.c
	src/core/fs_watch.c
	src/core/fs_watch.h
	src/core/fs.h
	src/core/heap.h
	src/core/jobs.c
	src/core/jobs.h
	src/core/lfmap.c
	src/core/lfmap.h
	src/core/memory.c
	src/core/thread.h
	src/core/utf8.c
)

set(RHEA_PLATFORM_SOURCES
	src/platform/platform.c
	src/platform/platform.h
	src/platform/null/null_platform.c
)

set(RHEA_RENDER_SOURCES
	src/render/draw.c
	src/render/draw.h
	src/render/font.c
	src/render/font_system.c
	src/render/bidi.c
	src/render/font.h
	src/render/font_raster.c
	src/render/image_decode.c
	src/render/renderer.c
	src/render/renderer.h
	src/render/texture.c
	src/render/shader.c
	src/render/null/null_backend.c
	src/resources/default_font.c
	src/resources/mono_font.c
)

set(RHEA_WIDGET_SOURCES
	src/widget/anim.c
	src/widget/events.c
	src/widget/layout.c
	src/widget/direction.c
	src/widget/paint.c
	src/widget/registry.c
	src/widget/style.c
	src/widget/theme.c
	src/widget/widget.c
	src/widget/widget.h
	src/widget/window.c
)

set(RHEA_WIDGETS_SOURCES
	src/widgets/common.c
	src/widgets/common.h
	src/widgets/textedit.c
	# panels
	src/widgets/background_blur.c
	src/widgets/border.c
	src/widgets/box_panel.c
	src/widgets/canvas.c
	src/widgets/expander.c
	src/widgets/grid.c
	src/widgets/overlay.c
	src/widgets/scroll_box.c
	src/widgets/size_box.c
	src/widgets/splitter.c
	src/widgets/switcher.c
	src/widgets/tab_view.c
	src/widgets/wrap_box.c
	# controls
	src/widgets/button.c
	src/widgets/checkbox.c
	src/widgets/color_picker.c
	src/widgets/timeline.c
	src/widgets/node_graph.c
	src/widgets/block_editor.c
	src/widgets/tile_view.c
	src/widgets/combo_box.c
	src/widgets/image.c
	src/widgets/label.c
	src/widgets/markdown.c
	src/widgets/list_view.c
	src/widgets/menu.c
	src/widgets/progress_bar.c
	src/widgets/slider.c
	src/widgets/spin_box.c
	src/widgets/syntax.c
	src/widgets/text_editor.c
	src/widgets/header_bar.c
	src/widgets/file_browser.c
	src/widgets/dialogs.c
	src/widgets/dock_area.c
	src/widgets/island.c
	src/widgets/text_input.c
	src/widgets/tree_view.c
	src/widgets/viewport.c
)

set(RHEA_XML_SOURCES
	src/xml/xml.h
	src/xml/xml_attributes.c
	src/xml/xml_components.c
	src/xml/xml_dom.c
	src/xml/xml_schema.c
	src/xml/xml_loader.c
	src/xml/xml_compiled.c
	src/xml/xml_watch.c
	src/xml/xml_parser.c
)

set(RHEA_DEFINITIONS "")
set(RHEA_LIBRARIES "")

# The HTTP(S) image loader uses WinHTTP even in a headless Windows build.
if(WIN32)
	list(APPEND RHEA_LIBRARIES winhttp)
endif()
if(APPLE)
	# Locale detection uses CoreFoundation even with the null window platform.
	find_library(RHEA_COREFOUNDATION_FRAMEWORK CoreFoundation REQUIRED)
	list(APPEND RHEA_LIBRARIES ${RHEA_COREFOUNDATION_FRAMEWORK})
endif()

# threads
if(WIN32)
	list(APPEND RHEA_CORE_SOURCES src/core/thread_win32.c)
else()
	list(APPEND RHEA_CORE_SOURCES src/core/thread_posix.c)
	set(THREADS_PREFER_PTHREAD_FLAG ON)
	find_package(Threads REQUIRED)
	list(APPEND RHEA_LIBRARIES Threads::Threads)
	# libm, and libdl for loading the Vulkan library at run time
	list(APPEND RHEA_LIBRARIES m ${CMAKE_DL_LIBS})
endif()

# window system
if(RHEA_PLATFORM_SELECTED STREQUAL "win32")
	list(APPEND RHEA_PLATFORM_SOURCES
		src/platform/win32/win32_platform.c
		src/platform/win32/win32_uia.c
	)
	list(APPEND RHEA_DEFINITIONS RHEA_PLATFORM_WIN32)
	list(APPEND RHEA_LIBRARIES user32 gdi32 shell32 comdlg32 ole32)
	if(MINGW)
		# some MinGW distributions declare the API of Windows XP unless told otherwise; Rhea needs Windows 7
		list(APPEND RHEA_DEFINITIONS _WIN32_WINNT=0x0601 WINVER=0x0601)
	endif()
elseif(RHEA_PLATFORM_SELECTED STREQUAL "x11")
	find_package(X11 REQUIRED)
	list(APPEND RHEA_PLATFORM_SOURCES
		src/platform/x11/x11_platform.c
		src/platform/atspi.c
		src/platform/x11/x11_keys.c
		src/platform/x11/x11_internal.h
	)
	list(APPEND RHEA_DEFINITIONS RHEA_PLATFORM_X11)
	list(APPEND RHEA_LIBRARIES ${X11_X11_LIB})
elseif(RHEA_PLATFORM_SELECTED STREQUAL "cocoa")
	if(NOT APPLE)
		message(FATAL_ERROR "Rhea: the cocoa platform is only available on macOS")
	endif()
	list(APPEND RHEA_PLATFORM_SOURCES src/platform/cocoa/cocoa_platform.m)
	list(APPEND RHEA_DEFINITIONS RHEA_PLATFORM_COCOA)
	find_library(RHEA_APPKIT_FRAMEWORK AppKit)
	find_library(RHEA_QUARTZCORE_FRAMEWORK QuartzCore)
	find_library(RHEA_METAL_FRAMEWORK Metal)
	if(NOT RHEA_APPKIT_FRAMEWORK OR NOT RHEA_QUARTZCORE_FRAMEWORK OR NOT RHEA_METAL_FRAMEWORK)
		message(FATAL_ERROR "Rhea: Cocoa builds require the AppKit, QuartzCore and Metal frameworks")
	endif()
	list(APPEND RHEA_LIBRARIES ${RHEA_APPKIT_FRAMEWORK} ${RHEA_QUARTZCORE_FRAMEWORK} ${RHEA_METAL_FRAMEWORK})
elseif(NOT RHEA_PLATFORM_SELECTED STREQUAL "null")
	message(FATAL_ERROR "Rhea: unknown RHEA_PLATFORM '${RHEA_PLATFORM_SELECTED}' (expected auto, win32, x11, cocoa or null)")
endif()

# Vulkan backend: only the headers are needed, the library is loaded at run time
if(RHEA_BACKEND_VULKAN)
	include(RheaVulkanHeaders)
	list(APPEND RHEA_RENDER_SOURCES
		src/render/vulkan/vk_backend.c
		src/render/vulkan/vk_backend.h
		src/render/vulkan/vk_device.c
		src/render/vulkan/vk_frame.c
		src/render/vulkan/vk_glass.c
		src/render/vulkan/vk_loader.c
		src/render/vulkan/vk_loader.h
		src/render/vulkan/vk_pipeline.c
		src/render/vulkan/vk_public.c
		src/render/vulkan/vk_surface.c
		src/render/vulkan/vk_texture.c
	)
	list(APPEND RHEA_DEFINITIONS RHEA_BACKEND_VULKAN_ENABLED)
	if(RHEA_REBUILD_SHADERS)
		include(RheaShaders)
		rhea_compile_shader(src/render/vulkan/shaders/ui.vert src/render/vulkan/generated/ui_vert_spv.h rvn_ui_vert_spv)
		rhea_compile_shader(src/render/vulkan/shaders/ui.frag src/render/vulkan/generated/ui_frag_spv.h rvn_ui_frag_spv)
		rhea_compile_shader(src/render/vulkan/shaders/blur.vert src/render/vulkan/generated/blur_vert_spv.h rvn_blur_vert_spv)
		rhea_compile_shader(src/render/vulkan/shaders/blur.frag src/render/vulkan/generated/blur_frag_spv.h rvn_blur_frag_spv)
		rhea_compile_shader(src/render/vulkan/shaders/effects/aurora.frag src/render/vulkan/generated/effect_aurora_spv.h rvn_effect_aurora_spv)
		rhea_compile_shader(src/render/vulkan/shaders/effects/shimmer.frag src/render/vulkan/generated/effect_shimmer_spv.h rvn_effect_shimmer_spv)
		rhea_compile_shader(src/render/vulkan/shaders/effects/neon.frag src/render/vulkan/generated/effect_neon_spv.h rvn_effect_neon_spv)
		rhea_compile_shader(src/render/vulkan/shaders/effects/ripple.frag src/render/vulkan/generated/effect_ripple_spv.h rvn_effect_ripple_spv)
		rhea_compile_shader(src/render/vulkan/shaders/effects/plasma.frag src/render/vulkan/generated/effect_plasma_spv.h rvn_effect_plasma_spv)
		rhea_compile_shader(src/render/vulkan/shaders/effects/grain.frag src/render/vulkan/generated/effect_grain_spv.h rvn_effect_grain_spv)
		rhea_compile_shader(src/render/vulkan/shaders/effects/spotlight.frag src/render/vulkan/generated/effect_spotlight_spv.h rvn_effect_spotlight_spv)
		rhea_compile_shader(src/render/vulkan/shaders/effects/mesh.frag src/render/vulkan/generated/effect_mesh_spv.h rvn_effect_mesh_spv)
	endif()
endif()

if(RHEA_WITH_STB_IMAGE)
	list(APPEND RHEA_DEFINITIONS RHEA_WITH_STB_IMAGE)
endif()

# ---------------------------------------------------------------------------
#  Library
# ---------------------------------------------------------------------------

if(RHEA_BUILD_SHARED)
	add_library(rhea SHARED)
	target_compile_definitions(rhea PRIVATE RHEA_BUILD_DLL INTERFACE RHEA_USE_DLL)
	set_target_properties(rhea PROPERTIES C_VISIBILITY_PRESET hidden)
else()
	add_library(rhea STATIC)
endif()
add_library(rhea::rhea ALIAS rhea)
# RHEA_REBUILD_SHADERS: the headers made from the GLSL shaders are built before the library
get_property(RHEA_SHADER_HEADERS GLOBAL PROPERTY RHEA_SHADER_HEADERS)
if(RHEA_SHADER_HEADERS)
	target_sources(rhea PRIVATE ${RHEA_SHADER_HEADERS})
endif()

# web pages (rhea_web.h): compiled into the same library
set(RHEA_WEB_SOURCES "")
if(RHEA_BUILD_WEB)
	set(RHEA_WEB_SOURCES
		web/include/rhea_web.h
		web/src/web_internal.h
		web/src/web_json.c
		web/src/web_browser.c
		web/src/web_view.c
		web/src/web_posix.c
		web/src/web_win32.c
	)
endif()

target_sources(rhea PRIVATE
	${RHEA_WEB_SOURCES}
	${RHEA_PUBLIC_HEADERS}
	${RHEA_CORE_SOURCES}
	${RHEA_PLATFORM_SOURCES}
	${RHEA_RENDER_SOURCES}
	${RHEA_WIDGET_SOURCES}
	${RHEA_WIDGETS_SOURCES}
	${RHEA_XML_SOURCES}
)
source_group(TREE "${CMAKE_CURRENT_SOURCE_DIR}" FILES
	${RHEA_PUBLIC_HEADERS} ${RHEA_CORE_SOURCES} ${RHEA_PLATFORM_SOURCES} ${RHEA_RENDER_SOURCES}
	${RHEA_WIDGET_SOURCES} ${RHEA_WIDGETS_SOURCES} ${RHEA_XML_SOURCES})

target_include_directories(rhea
	PUBLIC
		$<BUILD_INTERFACE:${CMAKE_CURRENT_SOURCE_DIR}/include>
		$<BUILD_INTERFACE:${CMAKE_CURRENT_SOURCE_DIR}/web/include>
		$<INSTALL_INTERFACE:include>
	PRIVATE
		${CMAKE_CURRENT_SOURCE_DIR}/third_party
)
target_compile_definitions(rhea PRIVATE ${RHEA_DEFINITIONS})
target_link_libraries(rhea PRIVATE ${RHEA_LIBRARIES})
set_target_properties(rhea PROPERTIES
	C_STANDARD 11
	C_STANDARD_REQUIRED ON
	C_EXTENSIONS OFF
	POSITION_INDEPENDENT_CODE ON
	VERSION ${PROJECT_VERSION}
	SOVERSION ${PROJECT_VERSION_MAJOR}
)
rhea_set_compiler_options(rhea)

if(MINGW AND RHEA_BUILD_SHARED)
	# the DLL is rhea.dll, as with Visual C++ (librhea.dll.a is what programs link with),
	# and it does not need the DLLs of the compiler to be shipped beside it
	set_target_properties(rhea PROPERTIES PREFIX "")
	target_link_options(rhea PRIVATE -static-libgcc)
endif()

if(RHEA_PLATFORM_SELECTED STREQUAL "x11")
	target_include_directories(rhea PRIVATE ${X11_INCLUDE_DIR})
endif()
if(RHEA_BACKEND_VULKAN)
	target_include_directories(rhea PRIVATE ${RHEA_VULKAN_INCLUDE_DIR})
endif()

message(STATUS "Rhea ${PROJECT_VERSION}: platform=${RHEA_PLATFORM_SELECTED} vulkan=${RHEA_BACKEND_VULKAN} shared=${RHEA_BUILD_SHARED}")

# ---------------------------------------------------------------------------
#  Examples, tools and tests
# ---------------------------------------------------------------------------

# rheac, the XMLC compiler, and rhea_target_xmlc() (cmake/RheaXMLC.cmake)
if(RHEA_BUILD_XMLC OR RHEA_BUILD_TESTS)
	add_subdirectory(tools/rheac)
endif()
include("${CMAKE_CURRENT_SOURCE_DIR}/cmake/RheaXMLC.cmake")

if(RHEA_BUILD_TESTS)
	enable_testing()
	add_subdirectory(tests)
	add_subdirectory(bindings)
endif()

# (before the examples: one of them shows web pages; after enable_testing: it has a test)
include(GNUInstallDirs)
if(RHEA_BUILD_WEB)
	add_subdirectory(web)
endif()

if(RHEA_BUILD_EXAMPLES)
	add_subdirectory(examples)
endif()

# (after enable_testing: the designer has a test of its own)
if(RHEA_BUILD_TOOLS)
	add_subdirectory(tools)
endif()

# ---------------------------------------------------------------------------
#  Install:  find_package(rhea)  +  target_link_libraries(app PRIVATE rhea::rhea)
# ---------------------------------------------------------------------------

include(GNUInstallDirs)
include(CMakePackageConfigHelpers)

install(TARGETS rhea EXPORT rheaTargets
	ARCHIVE DESTINATION ${CMAKE_INSTALL_LIBDIR}
	LIBRARY DESTINATION ${CMAKE_INSTALL_LIBDIR}
	RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR}
)
install(DIRECTORY include/rhea DESTINATION ${CMAKE_INSTALL_INCLUDEDIR})
install(FILES include/Rhea.h DESTINATION ${CMAKE_INSTALL_INCLUDEDIR})
install(EXPORT rheaTargets NAMESPACE rhea:: DESTINATION ${CMAKE_INSTALL_LIBDIR}/cmake/rhea)

set(RHEA_CONFIG_BINDIR "${CMAKE_INSTALL_BINDIR}")
configure_package_config_file(cmake/rheaConfig.cmake.in "${CMAKE_CURRENT_BINARY_DIR}/rheaConfig.cmake"
	INSTALL_DESTINATION ${CMAKE_INSTALL_LIBDIR}/cmake/rhea
	PATH_VARS RHEA_CONFIG_BINDIR)
write_basic_package_version_file("${CMAKE_CURRENT_BINARY_DIR}/rheaConfigVersion.cmake"
	VERSION ${PROJECT_VERSION} COMPATIBILITY SameMinorVersion)
install(FILES "${CMAKE_CURRENT_BINARY_DIR}/rheaConfig.cmake" "${CMAKE_CURRENT_BINARY_DIR}/rheaConfigVersion.cmake" cmake/RheaXMLC.cmake
	DESTINATION ${CMAKE_INSTALL_LIBDIR}/cmake/rhea)

# ---------------------------------------------------------------------------
#  Packages:  cmake --build <dir> --target package
#  (dist.bat and dist.sh build the complete ones: static and shared together)
# ---------------------------------------------------------------------------

if(RHEA_IS_TOP_LEVEL)
	install(FILES README.md THIRD_PARTY.md DESTINATION ${CMAKE_INSTALL_DATADIR}/rhea)
	install(DIRECTORY docs DESTINATION ${CMAKE_INSTALL_DATADIR}/rhea)
	# the licenses of what the library contains (THIRD_PARTY.md says what and why)
	file(GLOB RHEA_THIRD_PARTY_LICENSES RELATIVE "${CMAKE_CURRENT_SOURCE_DIR}/third_party" "third_party/*/LICENSE*" "third_party/*/OFL*")
	foreach(license ${RHEA_THIRD_PARTY_LICENSES})
		get_filename_component(component "${license}" DIRECTORY)
		install(FILES "third_party/${license}" DESTINATION ${CMAKE_INSTALL_DATADIR}/rhea/licenses/${component})
	endforeach()
	install(DIRECTORY bindings DESTINATION ${CMAKE_INSTALL_DATADIR}/rhea
		PATTERN "CMakeLists.txt" EXCLUDE PATTERN "target" EXCLUDE PATTERN "__pycache__" EXCLUDE PATTERN "Cargo.lock" EXCLUDE)

	if(MSVC)
		set(RHEA_PACKAGE_COMPILER "msvc")
	elseif(MINGW)
		set(RHEA_PACKAGE_COMPILER "mingw")
	else()
		string(TOLOWER "${CMAKE_C_COMPILER_ID}" RHEA_PACKAGE_COMPILER)
	endif()
	string(TOLOWER "${CMAKE_SYSTEM_NAME}-${CMAKE_SYSTEM_PROCESSOR}" RHEA_PACKAGE_SYSTEM)
	if(RHEA_BUILD_SHARED)
		set(RHEA_PACKAGE_KIND "shared")
	else()
		set(RHEA_PACKAGE_KIND "static")
	endif()
	set(CPACK_PACKAGE_NAME "rhea")
	set(CPACK_PACKAGE_VERSION "${PROJECT_VERSION}")
	set(CPACK_PACKAGE_DESCRIPTION_SUMMARY "${PROJECT_DESCRIPTION}")
	set(CPACK_PACKAGE_FILE_NAME "rhea-${PROJECT_VERSION}-${RHEA_PACKAGE_SYSTEM}-${RHEA_PACKAGE_COMPILER}-${RHEA_PACKAGE_KIND}")
	if(WIN32)
		set(CPACK_GENERATOR "ZIP")
	else()
		set(CPACK_GENERATOR "TGZ")
	endif()
	include(CPack)
endif()

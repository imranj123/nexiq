# Locates the Vulkan headers and sets RHEA_VULKAN_INCLUDE_DIR.
#
# Rhea only needs the headers: the Vulkan library (vulkan-1.dll, libvulkan.so.1)
# is loaded at run time, so nothing is linked. Search order:
#   1. RHEA_VULKAN_INCLUDE_DIR given on the command line
#   2. an installed Vulkan SDK / system package (find_package(Vulkan))
#   3. the Khronos Vulkan-Headers repository, downloaded with FetchContent

if(RHEA_VULKAN_INCLUDE_DIR)
	message(STATUS "Rhea: Vulkan headers from RHEA_VULKAN_INCLUDE_DIR = ${RHEA_VULKAN_INCLUDE_DIR}")
else()
	find_package(Vulkan QUIET)
	if(Vulkan_INCLUDE_DIRS)
		set(RHEA_VULKAN_INCLUDE_DIR "${Vulkan_INCLUDE_DIRS}")
		message(STATUS "Rhea: Vulkan headers found in ${RHEA_VULKAN_INCLUDE_DIR}")
	elseif(RHEA_FETCH_VULKAN_HEADERS)
		include(FetchContent)
		message(STATUS "Rhea: no Vulkan SDK found, fetching Khronos Vulkan-Headers")
		# Only the include folder is needed: the CMake project of the repository must not be configured.
		if(CMAKE_VERSION VERSION_LESS 3.18)
			FetchContent_Declare(rhea_vulkan_headers
				GIT_REPOSITORY https://github.com/KhronosGroup/Vulkan-Headers.git
				GIT_TAG v1.3.290
				GIT_SHALLOW TRUE
			)
			FetchContent_GetProperties(rhea_vulkan_headers)
			if(NOT rhea_vulkan_headers_POPULATED)
				FetchContent_Populate(rhea_vulkan_headers)
			endif()
		else()
			# a SOURCE_SUBDIR without CMakeLists.txt makes FetchContent_MakeAvailable download only
			FetchContent_Declare(rhea_vulkan_headers
				GIT_REPOSITORY https://github.com/KhronosGroup/Vulkan-Headers.git
				GIT_TAG v1.3.290
				GIT_SHALLOW TRUE
				SOURCE_SUBDIR rhea-headers-only
			)
			FetchContent_MakeAvailable(rhea_vulkan_headers)
		endif()
		set(RHEA_VULKAN_INCLUDE_DIR "${rhea_vulkan_headers_SOURCE_DIR}/include")
	else()
		message(FATAL_ERROR
			"Rhea: the Vulkan headers were not found. Install the Vulkan SDK, pass "
			"-DRHEA_VULKAN_INCLUDE_DIR=<folder containing vulkan/vulkan.h>, enable "
			"RHEA_FETCH_VULKAN_HEADERS, or disable the backend with -DRHEA_BACKEND_VULKAN=OFF.")
	endif()
endif()

if(NOT EXISTS "${RHEA_VULKAN_INCLUDE_DIR}/vulkan/vulkan.h")
	message(FATAL_ERROR "Rhea: ${RHEA_VULKAN_INCLUDE_DIR} does not contain vulkan/vulkan.h")
endif()

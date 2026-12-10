# Recompiles the GLSL shaders of the Vulkan backend into the SPIR-V headers
# kept in the repository (src/render/vulkan/generated). Only used when
# RHEA_REBUILD_SHADERS is ON: a normal build needs no shader compiler.

find_program(RHEA_GLSLANG NAMES glslangValidator glslang HINTS ENV VULKAN_SDK PATH_SUFFIXES Bin bin)
find_program(RHEA_GLSLC NAMES glslc HINTS ENV VULKAN_SDK PATH_SUFFIXES Bin bin)
if(NOT RHEA_GLSLANG AND NOT RHEA_GLSLC)
	message(FATAL_ERROR "RHEA_REBUILD_SHADERS needs glslangValidator or glslc (both come with the Vulkan SDK)")
endif()

# rhea_compile_shader(<source.glsl> <output header> <C symbol>)
function(rhea_compile_shader source header symbol)
	set(source_path "${CMAKE_CURRENT_SOURCE_DIR}/${source}")
	set(header_path "${CMAKE_CURRENT_SOURCE_DIR}/${header}")
	get_filename_component(name "${source}" NAME)
	set(spirv "${CMAKE_CURRENT_BINARY_DIR}/${name}.spv")
	if(RHEA_GLSLANG)
		set(compile ${RHEA_GLSLANG} -V --quiet -I${CMAKE_CURRENT_SOURCE_DIR}/include/rhea/shaders -o "${spirv}" "${source_path}")
	else()
		set(compile ${RHEA_GLSLC} -O -I${CMAKE_CURRENT_SOURCE_DIR}/include/rhea/shaders -o "${spirv}" "${source_path}")
	endif()
	add_custom_command(
		OUTPUT "${header_path}"
		COMMAND ${compile}
		COMMAND ${CMAKE_COMMAND} -DINPUT=${spirv} -DOUTPUT=${header_path} -DSYMBOL=${symbol} -DSOURCE=${source}
			-P "${CMAKE_CURRENT_SOURCE_DIR}/cmake/RheaEmbedSpirv.cmake"
		DEPENDS "${source_path}" "${CMAKE_CURRENT_SOURCE_DIR}/cmake/RheaEmbedSpirv.cmake" "${CMAKE_CURRENT_SOURCE_DIR}/include/rhea/shaders/rhea_effect.glsl"
		COMMENT "Rhea: compiling ${source}"
		VERBATIM
	)
	# (the library is made after the shaders are listed: it takes these headers then)
	set_property(GLOBAL APPEND PROPERTY RHEA_SHADER_HEADERS "${header_path}")
endfunction()

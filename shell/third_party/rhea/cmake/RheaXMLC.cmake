# Rhea - XMLC: interfaces written in XML with their C code, compiled by rheac.
#
#   add_executable(app main.xmlc other.c)
#   target_link_libraries(app PRIVATE rhea::rhea)
#   rhea_target_xmlc(app)                 # every .xmlc (C) and .xmlc++/.xmlcpp (C++) among the sources of app
#   rhea_target_xmlc(app more/panel.xmlc) # or the files given
#
# Each .xmlc becomes <build>/rheac/<path>.xmlc.c (rebuilt when the .xmlc
# changes) and is compiled with the target; the compiler errors point into
# the .xmlc. A file "panel.xmlc" gives the function Rid panel_create(void).
# Plain .xml files stay interpreted at run time (Rwindow_create_from_xml_file).
#
# RHEA_RHEAC: the rheac program (set by find_package(rhea), or the rheac
# target when Rhea is built in the same tree).

function(rhea_target_xmlc target)
	if(TARGET rheac)
		set(_rheac "$<TARGET_FILE:rheac>")
		set(_rheac_dep rheac)
	elseif(RHEA_RHEAC)
		set(_rheac "${RHEA_RHEAC}")
		set(_rheac_dep "${RHEA_RHEAC}")
	else()
		message(FATAL_ERROR "rhea_target_xmlc: rheac was not found (RHEA_RHEAC)")
	endif()

	set(_files ${ARGN})
	if(NOT _files)
		get_target_property(_sources ${target} SOURCES)
		foreach(_source IN LISTS _sources)
			if(_source MATCHES "\\.(xmlc|xmlc\\+\\+|xmlcpp)$")
				list(APPEND _files "${_source}")
			endif()
		endforeach()
	endif()

	foreach(_file IN LISTS _files)
		get_filename_component(_absolute "${_file}" ABSOLUTE)
		file(RELATIVE_PATH _relative "${CMAKE_CURRENT_SOURCE_DIR}" "${_absolute}")
		if(_relative MATCHES "^\\.\\." OR IS_ABSOLUTE "${_relative}")
			# outside of this folder: by its name
			get_filename_component(_relative "${_absolute}" NAME)
		endif()
		# C++ for .xmlc++ and .xmlcpp, C for .xmlc
		if(_absolute MATCHES "\\.(xmlc\\+\\+|xmlcpp)$")
			string(REPLACE "+" "p" _relative "${_relative}")
			set(_output "${CMAKE_CURRENT_BINARY_DIR}/rheac/${_relative}.cpp")
		else()
			set(_output "${CMAKE_CURRENT_BINARY_DIR}/rheac/${_relative}.c")
		endif()
		get_filename_component(_output_dir "${_output}" DIRECTORY)
		add_custom_command(
			OUTPUT "${_output}"
			COMMAND "${CMAKE_COMMAND}" -E make_directory "${_output_dir}"
			COMMAND ${_rheac} "${_absolute}" -o "${_output}"
			DEPENDS "${_absolute}" ${_rheac_dep}
			COMMENT "rheac ${_relative}"
			VERBATIM)
		# the .xmlc stays in the project (IDE), the generated C is what is compiled
		target_sources(${target} PRIVATE "${_absolute}" "${_output}")
		set_source_files_properties("${_absolute}" PROPERTIES HEADER_FILE_ONLY ON)
		set_source_files_properties("${_output}" PROPERTIES GENERATED ON)
		source_group("XMLC" FILES "${_absolute}")
		source_group("XMLC\\generated" FILES "${_output}")
	endforeach()
endfunction()

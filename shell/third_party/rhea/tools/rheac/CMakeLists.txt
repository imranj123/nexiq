# rheac: the XMLC compiler (an .xmlc file -> one C file). See rheac.c and cmake/RheaXMLC.cmake.
# It runs on the build machine and depends on nothing: it is installed in bin/ next to the library.
include(GNUInstallDirs)
add_executable(rheac rheac.c)
set_target_properties(rheac PROPERTIES C_STANDARD 99 FOLDER "tools")
if(MSVC)
	target_compile_definitions(rheac PRIVATE _CRT_SECURE_NO_WARNINGS)
endif()
install(TARGETS rheac RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR})

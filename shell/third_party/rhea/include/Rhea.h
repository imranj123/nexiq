/**
 * Rhea
 *
 * Lightweight, multithreaded, retained-mode GUI library in C with a Slate-like
 * layout model, a Vulkan renderer, native windowing and XML descriptions.
 *
 * This single header includes the whole API:
 *
 *     #include <Rhea.h>
 *
 *     int main(void) {
 *         Rinit(R_BACKEND_VULKAN);
 *         Rid window = Rwindow_create("Hello", 640, 480, R_WINDOW_DEFAULT);
 *         Rwindow_set_content(window, Rlabel_create("Hello, world"));
 *         while (Rwait_frame(-1.0)) {}
 *         Rshutdown();
 *         return 0;
 *     }
 *
 * The headers can also be included one by one:
 *
 *     rhea/rhea_core.h         lifecycle, the loop, memory, threads, actions, errors
 *     rhea/rhea_window.h       windows, input events, drag and drop
 *     rhea/rhea_style.h        themes, colors, metrics, materials
 *     rhea/rhea_resources.h    fonts, textures
 *     rhea/rhea_widget.h       widget tree, slots, common properties, transitions
 *     rhea/rhea_layout.h       panels
 *     rhea/rhea_controls.h     labels, buttons, inputs, lists, menus...
 *     rhea/rhea_text_editor.h  multi-line text editor and its languages
 *     rhea/rhea_shell.h        header bar, docked panels, island
 *     rhea/rhea_tools.h        color picker, timeline, node graph
 *     rhea/rhea_dialogs.h      dialogs, message boxes, file dialogs, file browser
 *     rhea/rhea_viewport.h     content rendered by the application
 *     rhea/rhea_draw.h         custom widgets: painting, springs
 *     rhea/rhea_xml.h          interfaces in XML, declared tags, documents
 *     rhea/rhea_vulkan.h       sharing the Vulkan device of the library
 *     rhea/rhea_backend.h      writing a rendering backend
 */

#ifndef RHEA_H
#define RHEA_H

#include "rhea/rhea_core.h"
#include "rhea/rhea_window.h"
#include "rhea/rhea_style.h"
#include "rhea/rhea_resources.h"
#include "rhea/rhea_widget.h"
#include "rhea/rhea_layout.h"
#include "rhea/rhea_controls.h"
#include "rhea/rhea_text_editor.h"
#include "rhea/rhea_shell.h"
#include "rhea/rhea_tools.h"
#include "rhea/rhea_dialogs.h"
#include "rhea/rhea_viewport.h"
#include "rhea/rhea_draw.h"
#include "rhea/rhea_shader.h"
#include "rhea/rhea_xml.h"
#include "rhea/rhea_locale.h"
#include "rhea/rhea_accessibility.h"
#include "rhea/rhea_vulkan.h"
#include "rhea/rhea_backend.h"

#endif /* RHEA_H */

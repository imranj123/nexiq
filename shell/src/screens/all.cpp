#include "ui/screens.h"

namespace nexiq {

Screen boot_screen();
Screen power_screen();
Screen menu_screen();
Screen content_empty_screen();
Screen content_updating_screen();
Screen kit_screen();
Screen sample_screen();
std::vector<Screen> setup_screens();
std::vector<Screen> system_screens();
std::vector<Screen> face_screens();

#ifdef NEXIQ_RHEA_SETTINGS
void add_review_screens(Screens& screens);
#endif

void add_all_screens(Screens& screens) {
  screens.add(boot_screen());
  screens.add(power_screen());
  screens.add(menu_screen());
  screens.add(content_empty_screen());
  screens.add(content_updating_screen());
  screens.add(kit_screen());
  screens.add(sample_screen());
  for (Screen& s : setup_screens()) screens.add(std::move(s));
  for (Screen& s : system_screens()) screens.add(std::move(s));
  for (Screen& s : face_screens()) screens.add(std::move(s));
#ifdef NEXIQ_RHEA_SETTINGS
  add_review_screens(screens);
#endif
}

}  // namespace nexiq

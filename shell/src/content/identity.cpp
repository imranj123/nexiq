#include "content/identity.h"

#include <grp.h>
#include <pwd.h>
#include <unistd.h>

#include <cstdlib>
#include <vector>

#if defined(__linux__)
#include <sys/prctl.h>
#endif

namespace nexiq {

bool adopt_content_identity() {
  const char* user = std::getenv("NEXIQ_CONTENT_USER");
#if defined(NEXIQ_DRM)
  if (!user || !*user) user = "nexiq-content";
#else
  if (!user || !*user) return true;
#endif
  std::vector<char> buffer(16384);
  passwd account{}, *found = nullptr;
  if (getpwnam_r(user, &account, buffer.data(), buffer.size(), &found) != 0 || !found || account.pw_uid == 0)
    return false;
  if (geteuid() == 0) {
    if (initgroups(user, account.pw_gid) != 0 || setgid(account.pw_gid) != 0 || setuid(account.pw_uid) != 0)
      return false;
  }
  if (getuid() != account.pw_uid || geteuid() != account.pw_uid || getgid() != account.pw_gid ||
      getegid() != account.pw_gid)
    return false;
#if defined(__linux__)
  if (prctl(PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) != 0) return false;
#endif
  unsetenv("NEXIQ_MANAGEMENT_SOCKET");
  return true;
}

}  // namespace nexiq

#include <gtest/gtest.h>
#include <sys/wait.h>
#include <unistd.h>

#include <cstdlib>

#include "content/identity.h"

#if defined(__linux__)
#include <pwd.h>
#include <sys/prctl.h>
#endif

namespace nexiq {
namespace {

TEST(ContentIdentity, MissingOrRootAccountsFailClosed) {
  for (const char* name : {"nexiq-account-that-does-not-exist", "root"}) {
    const pid_t child = fork();
    ASSERT_GE(child, 0);
    if (child == 0) {
      setenv("NEXIQ_CONTENT_USER", name, 1);
      _exit(adopt_content_identity() ? 1 : 0);
    }
    int status = 0;
    ASSERT_EQ(waitpid(child, &status, 0), child);
    ASSERT_TRUE(WIFEXITED(status));
    EXPECT_EQ(WEXITSTATUS(status), 0);
  }
}

#if defined(__linux__)
TEST(ContentIdentity, DropsRootAndSavedCredentialsBeforeOpeningContent) {
  if (geteuid() != 0 || !getpwnam("nobody")) GTEST_SKIP() << "requires a root Linux test container";
  const pid_t child = fork();
  ASSERT_GE(child, 0);
  if (child == 0) {
    setenv("NEXIQ_CONTENT_USER", "nobody", 1);
    setenv("NEXIQ_MANAGEMENT_SOCKET", "/run/nexiq/management.sock", 1);
    const bool isolated = adopt_content_identity() && getuid() != 0 && geteuid() != 0 && getgid() != 0 &&
                          setuid(0) != 0 && setgid(0) != 0 && prctl(PR_GET_NO_NEW_PRIVS, 0, 0, 0, 0) == 1 &&
                          !std::getenv("NEXIQ_MANAGEMENT_SOCKET");
    _exit(isolated ? 0 : 1);
  }
  int status = 0;
  ASSERT_EQ(waitpid(child, &status, 0), child);
  ASSERT_TRUE(WIFEXITED(status));
  EXPECT_EQ(WEXITSTATUS(status), 0);
}
#endif

}  // namespace
}  // namespace nexiq

/* Link wrappers: no test can open a real mailbox or program OTP. */
#include <stdint.h>
#include <stdlib.h>
#include <sys/types.h>
uid_t __wrap_geteuid(void) { return 0; }
int __wrap_open(const char *path, int flags, ...) { (void)path; (void)flags; return getenv("MISSING") ? -1 : 42; }
int __wrap_close(int fd) { return fd==42 ? 0 : -1; }
int __wrap_ioctl(int fd, unsigned long request, void *buffer)
{
    (void)request;
    uint32_t *w=buffer;
    if (fd!=42 || w[0]!=96 || w[2]!=0x00030081 || w[3]!=72 || w[5]!=0 || w[6]!=16) return -1;
    if (getenv("FAILED")) return -1;
    w[1]=0x80000000;
    w[4]=getenv("SHORT") ? 0x80000040 : 0x80000048;
    for (int i=0;i<16;i++) w[7+i]=getenv("ZERO") ? 0 : 0x01020304;
    return 0;
}

/* CM5-only, read-only adapter for Pi firmware's device-secret mailbox API.
 * Protocol: raspberrypi/rpi-eeprom tools/rpi-otp-private-key, tag 0x30081.
 * No API here can write OTP. Output is opaque binary, never printable text.
 */
#include <fcntl.h>
#include <stdint.h>
#include <stdio.h>
#include <sys/ioctl.h>
#include <unistd.h>

int main(int argc, char **argv)
{
    (void)argv;
    if (argc != 1 || geteuid() != 0) return 2;
    uint32_t words[24] = {96, 0, 0x00030081, 72, 72, 0, 16};
    uint8_t secret[64];
    int fd = open("/dev/vcio", O_RDONLY | O_CLOEXEC | O_NOFOLLOW);
    if (fd < 0) return 1;
    int status = ioctl(fd, _IOWR(100, 0, char *), words);
    close(fd);
    if (status < 0 || words[1] != 0x80000000 || words[4] != 0x80000048 ||
        words[5] != 0 || words[6] != 16) return 1;
    uint32_t nonzero = 0;
    for (unsigned i=0; i<16; i++) {
        uint32_t v=words[7+i];
        nonzero |= v;
        /* Match the official helper's word-hex → binary ordering. */
        for (unsigned j=0; j<4; j++) secret[4*i+j]=(uint8_t)(v>>(24-8*j));
    }
    if (!nonzero) return 1;
    int result = fwrite(secret,1,sizeof secret,stdout)==sizeof secret && fflush(stdout)==0 ? 0 : 1;
    volatile uint8_t *wipe=secret;
    for (unsigned i=0; i<sizeof secret; i++) wipe[i]=0;
    volatile uint32_t *clear=words;
    for (unsigned i=0; i<24; i++) clear[i]=0;
    return result;
}

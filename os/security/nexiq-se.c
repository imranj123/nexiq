/* Runtime ATECC608 identity and rollback floor: no provisioning or private-key export operations. */
#include <cryptoauthlib.h>
#include <errno.h>
#include <fcntl.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/file.h>
#include <unistd.h>

#ifndef NEXIQ_SE_LOCK_PATH
#define NEXIQ_SE_LOCK_PATH "/run/nexiq/secure-element.lock"
#endif

/* Counter 1 is the OS's security-epoch floor (ADR 0027); counter 0 stays free for key-use limits. */
#define FLOOR_COUNTER 1
/* The chip counts to 2097151 and can never count down: refuse a jump that looks like a typo. */
#define FLOOR_MAX 2097151UL
#define FLOOR_STEP_MAX 16UL

static int usage(void)
{
    fputs("usage: nexiq-se public-key|sign|counter|raise-counter N\n", stderr);
    return 2;
}

/* The epoch to raise the floor to: digits only, within the chip's range. */
static bool parse_target(const char *text, unsigned long *out)
{
    if (!*text || strlen(text) > 7) return false;
    for (const char *p = text; *p; ++p)
        if (*p < '0' || *p > '9') return false;
    *out = strtoul(text, NULL, 10);
    return *out <= FLOOR_MAX;
}

int main(int argc, char **argv)
{
    unsigned char input[32], output[64];
    bool config_locked = false, data_locked = false, slot_locked = false;
    unsigned long target = 0;
    int result = 1;
    if (argc < 2) return usage();
    const char *op = argv[1];
    const bool identity = !strcmp(op, "public-key") || !strcmp(op, "sign");
    const bool counter = !strcmp(op, "counter");
    const bool raise = !strcmp(op, "raise-counter");
    if (!(identity || counter) && !raise) return usage();
    if (raise ? argc != 3 : argc != 2) return usage();
    if (raise && !parse_target(argv[2], &target)) {
        fputs("raise-counter needs an epoch from 0 to 2097151\n", stderr);
        return 2;
    }
    if (!strcmp(op, "sign")) {
        if (fread(input, 1, sizeof input, stdin) != sizeof input || fgetc(stdin) != EOF) {
            fputs("sign requires one 32-byte digest\n", stderr);
            return 2;
        }
    }
    /* Created by tmpfiles; O_NOFOLLOW prevents redirecting the lock. */
    int lock = open(NEXIQ_SE_LOCK_PATH, O_RDWR | O_CLOEXEC | O_NOFOLLOW);
    if (lock < 0 || flock(lock, LOCK_EX) < 0) {
        fputs("secure-element lock unavailable\n", stderr);
        if (lock >= 0) close(lock);
        return 1;
    }
    ATCAIfaceCfg cfg = cfg_ateccx08a_i2c_default;
    cfg.atcai2c.bus = 1;
    cfg.atcai2c.address = 0xc0; /* 7-bit address 0x60 in CryptoAuthLib's 8-bit form. */
    cfg.atcai2c.baud = 100000;
    if (atcab_init(&cfg) != ATCA_SUCCESS) goto done;
    if (atcab_is_locked(LOCK_ZONE_CONFIG, &config_locked) != ATCA_SUCCESS ||
        atcab_is_locked(LOCK_ZONE_DATA, &data_locked) != ATCA_SUCCESS ||
        atcab_is_slot_locked(0, &slot_locked) != ATCA_SUCCESS ||
        !config_locked || !data_locked || !slot_locked) {
        fputs("identity chip configuration, data and slot 0 must be locked\n", stderr);
        goto release;
    }
    if (counter || raise) {
        uint32_t value = 0;
        if (atcab_counter_read(FLOOR_COUNTER, &value) != ATCA_SUCCESS) goto release;
        if (raise && target > value) {
            if (target - value > FLOOR_STEP_MAX) {
                fprintf(stderr, "refusing to raise the floor from %lu to %lu: more than %lu at once\n",
                        (unsigned long)value, target, FLOOR_STEP_MAX);
                goto release;
            }
            while (value < target)
                if (atcab_counter_increment(FLOOR_COUNTER, &value) != ATCA_SUCCESS) goto release;
        }
        /* A target at or below the floor changes nothing: the counter only goes up. */
        if (printf("%lu\n", (unsigned long)value) > 0 && fflush(stdout) == 0) result = 0;
        goto release;
    }
    ATCA_STATUS status = !strcmp(op, "public-key")
        ? atcab_get_pubkey(0, output) : atcab_sign(0, input, output);
    if (status == ATCA_SUCCESS && fwrite(output, 1, sizeof output, stdout) == sizeof output &&
        fflush(stdout) == 0) result = 0;
release:
    atcab_release();
done:
    close(lock);
    return result;
}

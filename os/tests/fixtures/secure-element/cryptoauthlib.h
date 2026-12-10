/* Behavioral fixture; production is separately compiled against CryptoAuthLib. */
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#define ATCA_SUCCESS 0
#define LOCK_ZONE_CONFIG 0
#define LOCK_ZONE_DATA 1
typedef int ATCA_STATUS;
typedef struct { struct { int bus, address, baud; } atcai2c; } ATCAIfaceCfg;
static ATCAIfaceCfg cfg_ateccx08a_i2c_default;
static int atcab_init(ATCAIfaceCfg *c) { return c->atcai2c.bus==1 && c->atcai2c.address==0xc0 ? 0 : 1; }
static int atcab_is_locked(uint8_t zone, bool *locked) { const char *v=getenv("NEXIQ_TEST_UNLOCKED"); *locked=!(v && atoi(v)==zone); return 0; }
static int atcab_is_slot_locked(uint16_t slot, bool *locked) { *locked=!getenv("NEXIQ_TEST_SLOT_UNLOCKED"); return slot==0 ? 0 : 1; }
static int atcab_get_pubkey(uint16_t slot, uint8_t *out) { memset(out,0x42,64); return slot; }
static int atcab_sign(uint16_t slot,const uint8_t *digest,uint8_t *out) { memcpy(out,digest,32); memcpy(out+32,digest,32); return slot; }
/* Counter 1 lives in NEXIQ_TEST_COUNTER_FILE so increments persist across calls, as the chip's do. */
static int fixture_counter(uint32_t *v, int add) {
  const char *path=getenv("NEXIQ_TEST_COUNTER_FILE"); unsigned long n=0;
  if(!path) return 1;
  FILE *f=fopen(path,"r"); if(f){ if(fscanf(f,"%lu",&n)!=1) n=0; fclose(f); }
  n+=add; f=fopen(path,"w"); if(!f) return 1; fprintf(f,"%lu",n); fclose(f);
  *v=(uint32_t)n; return 0;
}
static int atcab_counter_read(uint16_t id, uint32_t *v) { return id==1 ? fixture_counter(v,0) : 1; }
static int atcab_counter_increment(uint16_t id, uint32_t *v) { return id==1 ? fixture_counter(v,1) : 1; }
static int atcab_release(void) { return 0; }

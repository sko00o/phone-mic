#pragma once
#include <stdint.h>
int pm_device(void);
int pm_in_use(void);
int pm_default(void);
int pm_open(int select_input);
void pm_close(void);
void pm_write(const void *data, int n);
void pm_reset(void);
uint64_t pm_played(void);
uint64_t pm_drops(void);
uint64_t pm_underruns(void);

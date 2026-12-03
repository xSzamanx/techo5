/* Stand-in for echo-dot-assist's statefile.h: wakealign.c only writes its speaker adaptation through it. */
#ifndef STATEFILE_H
#define STATEFILE_H
#include <stddef.h>
#include <sys/types.h>
int statefile_write(const char *path, mode_t mode, const void *data, size_t len);
#endif

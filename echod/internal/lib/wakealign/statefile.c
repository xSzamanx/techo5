/* statefile_write as echo-dot-assist's statefile.c does it: a temporary file, fsync, rename, fsync of the folder, so a
 * power cut leaves the old file or the new one, never an empty one. */
#define _POSIX_C_SOURCE 200809L
#include "statefile.h"
#include <fcntl.h>
#include <libgen.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

int statefile_write(const char *path, mode_t mode, const void *data, size_t len)
{
    char tmp[1024], dir[1024];
    if (snprintf(tmp, sizeof tmp, "%s.tmp", path) >= (int)sizeof tmp) return -1;
    int fd = open(tmp, O_WRONLY | O_CREAT | O_TRUNC | O_CLOEXEC, mode);
    if (fd < 0) return -1;
    const char *p = data; size_t left = len;
    while (left) {
        ssize_t w = write(fd, p, left);
        if (w <= 0) { close(fd); unlink(tmp); return -1; }
        p += w; left -= (size_t)w;
    }
    if (fsync(fd) || close(fd)) { unlink(tmp); return -1; }
    if (rename(tmp, path)) { unlink(tmp); return -1; }
    snprintf(dir, sizeof dir, "%s", path);
    int d = open(dirname(dir), O_RDONLY | O_CLOEXEC);
    if (d >= 0) { fsync(d); close(d); }
    return 0;
}

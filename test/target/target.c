#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#ifdef _WIN32
#include <windows.h>
#else
#include <pthread.h>
#include <sys/prctl.h>
#include <unistd.h>
#endif

struct player {
    char reserved[16];
    volatile int health;
    volatile float stamina;
    volatile int ammo;
};

struct player *volatile current_player;

void take_damage(void);

#if defined(_WIN64) || defined(__x86_64__)
__asm__(
    ".globl take_damage\n"
    "take_damage:\n"
    "    movq current_player(%rip), %rax\n"
    "    subl $7, 16(%rax)\n"
    "    ret\n");
#elif defined(__linux__)
__asm__(
    ".globl take_damage\n"
    "take_damage:\n"
    "    movl current_player, %eax\n"
    "    subl $7, 16(%eax)\n"
    "    ret\n");
#else
__asm__(
    ".globl _take_damage\n"
    "_take_damage:\n"
    "    movl _current_player, %eax\n"
    "    subl $7, 16(%eax)\n"
    "    ret\n");
#endif

#ifdef _WIN32
static void prepare(void)
{
}

static void pause_game(void)
{
    Sleep(100);
}
#else
static void *work(void *argument)
{
    usleep(3000);
    return argument;
}

static void *start_workers(void *argument)
{
    for (;;) {
        pthread_t worker;
        if (pthread_create(&worker, NULL, work, NULL) == 0) {
            pthread_join(worker, NULL);
        }
    }

    return argument;
}

static void prepare(void)
{
    if (getenv("TARGET_PROTECTED") == NULL) {
        prctl(PR_SET_PTRACER, PR_SET_PTRACER_ANY, 0, 0, 0);
    }

    for (int index = 0; index < 4; index++) {
        pthread_t starter;
        pthread_create(&starter, NULL, start_workers, NULL);
    }
}

static void pause_game(void)
{
    usleep(100000);
}
#endif

static void move_player(void)
{
    struct player *moved = malloc(sizeof(*moved));
    if (moved == NULL) {
        exit(1);
    }

    if (current_player == NULL) {
        memset(moved, 0, sizeof(*moved));
        moved->health = 100000;
        moved->stamina = 100.0f;
        moved->ammo = 30;
    } else {
        memcpy(moved, (const void *)current_player, sizeof(*moved));
    }

    current_player = moved;
}

int main(int count, char **arguments)
{
    int ticks = count > 1 ? atoi(arguments[1]) * 10 : 600;
    FILE *output = count > 2 ? fopen(arguments[2], "w") : stdout;
    if (output == NULL) {
        return 1;
    }

    prepare();
    for (int tick = 0; tick < ticks; tick++) {
        if (tick % 80 == 0) {
            move_player();
        }

        take_damage();
        current_player->stamina -= 0.5f;
        fprintf(output, "health=%d stamina=%.1f ammo=%d\n", current_player->health, current_player->stamina, current_player->ammo);
        fflush(output);
        pause_game();
    }

    return 0;
}

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <windows.h>

struct player {
    char reserved[16];
    volatile int health;
    volatile float stamina;
    volatile int ammo;
};

struct player *volatile current_player;

void take_damage(void);

#ifdef _WIN64
__asm__(
    ".globl take_damage\n"
    "take_damage:\n"
    "    movq current_player(%rip), %rax\n"
    "    subl $7, 16(%rax)\n"
    "    ret\n");
#else
__asm__(
    ".globl _take_damage\n"
    "_take_damage:\n"
    "    movl _current_player, %eax\n"
    "    subl $7, 16(%eax)\n"
    "    ret\n");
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

    for (int tick = 0; tick < ticks; tick++) {
        if (tick % 80 == 0) {
            move_player();
        }

        take_damage();
        current_player->stamina -= 0.5f;
        fprintf(output, "health=%d stamina=%.1f ammo=%d\n", current_player->health, current_player->stamina, current_player->ammo);
        fflush(output);
        Sleep(100);
    }

    return 0;
}

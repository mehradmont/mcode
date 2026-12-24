#include <stdio.h>
int main(int c, char **v) { printf("going to fail\n"); fflush(stdout); int *p = (int*)(long long)(c * 8); *p = 3; return 0; }

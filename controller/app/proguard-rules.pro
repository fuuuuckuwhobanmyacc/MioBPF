# MioBPF controller release R8 rules.
#
# Compose, AndroidX and Miuix ship consumer rules. Keep this file small and add
# targeted keep rules only for classes that real release-device testing proves
# are reached through reflection.
-dontwarn org.jetbrains.annotations.**

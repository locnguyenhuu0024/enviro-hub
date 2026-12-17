import 'package:flutter/material.dart';

ThemeData appTheme(Brightness brightness) => ThemeData(
  useMaterial3: true,
  colorScheme: ColorScheme.fromSeed(
    seedColor: const Color(0xff28715a),
    brightness: brightness,
  ),
  materialTapTargetSize: MaterialTapTargetSize.padded,
  inputDecorationTheme: const InputDecorationTheme(
    border: OutlineInputBorder(),
    floatingLabelBehavior: FloatingLabelBehavior.always,
  ),
);

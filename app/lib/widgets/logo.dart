import 'package:flutter/material.dart';

import '../theme.dart';

/// The Melopet brand logo (dog, cat and wordmark) on a white tile, so the pink
/// stays clear in both themes. Built by tool/make_icons.py.
class MelopetLogo extends StatelessWidget {
  final double size;
  final bool withText;

  /// Round avatar version (chat header, list avatars).
  final bool circle;
  const MelopetLogo({super.key, this.size = 72, this.withText = false, this.circle = false});

  @override
  Widget build(BuildContext context) {
    final mark = Container(
      width: size,
      height: size,
      padding: EdgeInsets.all(size * (circle ? .1 : .05)),
      decoration: BoxDecoration(
        color: Colors.white,
        shape: circle ? BoxShape.circle : BoxShape.rectangle,
        borderRadius: circle ? null : BorderRadius.circular(size * .24),
        boxShadow: [BoxShadow(color: MP.pink.withValues(alpha: .5), blurRadius: size * .35, offset: Offset(0, size * .1))],
      ),
      child: Image.asset('assets/images/logo.png', fit: BoxFit.contain, filterQuality: FilterQuality.medium),
    );
    if (!withText) return mark;
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        mark,
        SizedBox(height: size * .18),
        Text(
          'ملوپت',
          style: TextStyle(fontSize: size * .36, fontWeight: FontWeight.w900, color: Theme.of(context).colorScheme.primary),
        ),
        Text(
          'MELOPET VETERINARY LAB',
          style: TextStyle(
            fontSize: size * .12,
            letterSpacing: 2,
            fontWeight: FontWeight.w600,
            color: Theme.of(context).colorScheme.onSurface.withValues(alpha: .78),
          ),
        ),
      ],
    );
  }
}

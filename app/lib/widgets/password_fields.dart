import 'package:flutter/material.dart';

import 'form_bits.dart';

/// "رمز عبور" + "تکرار رمز" with a show/hide button; used by sign-up, password reset and
/// password change. The same length rule as the server (8+ characters).
class PasswordFields extends StatefulWidget {
  final TextEditingController password;
  final TextEditingController confirm;
  final String label;
  const PasswordFields({super.key, required this.password, required this.confirm, this.label = 'رمز عبور'});
  @override
  State<PasswordFields> createState() => _PasswordFieldsState();
}

class _PasswordFieldsState extends State<PasswordFields> {
  bool _hidden = true;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        Field(
          widget.password,
          widget.label,
          icon: Icons.lock_rounded,
          required: true,
          ltr: true,
          obscure: _hidden,
          validator: passwordValidator,
          hint: 'حداقل ۸ کاراکتر',
        ),
        Field(
          widget.confirm,
          'تکرار ${widget.label}',
          icon: Icons.lock_outline_rounded,
          required: true,
          ltr: true,
          obscure: _hidden,
          validator: (_) => widget.confirm.text == widget.password.text ? null : 'تکرار رمز یکسان نیست',
        ),
        Align(
          alignment: AlignmentDirectional.centerStart,
          child: TextButton.icon(
            onPressed: () => setState(() => _hidden = !_hidden),
            icon: Icon(_hidden ? Icons.visibility_rounded : Icons.visibility_off_rounded, size: 18),
            label: Text(_hidden ? 'نمایش رمز' : 'پنهان کردن رمز'),
          ),
        ),
      ],
    );
  }
}

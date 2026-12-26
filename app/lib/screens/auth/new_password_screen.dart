import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../services/api.dart';
import '../../state/app_state.dart';
import '../../utils/format.dart';
import '../../widgets/glass.dart';
import '../../widgets/password_fields.dart';
import '../../widgets/form_bits.dart';

/// Last step of "forgot password": choose a new password; the clinic is then signed in.
class NewPasswordScreen extends StatefulWidget {
  final String mobile;
  final String proof;
  const NewPasswordScreen({super.key, required this.mobile, required this.proof});
  @override
  State<NewPasswordScreen> createState() => _NewPasswordScreenState();
}

class _NewPasswordScreenState extends State<NewPasswordScreen> {
  final _password = TextEditingController();
  final _confirm = TextEditingController();
  final _form = GlobalKey<FormState>();
  bool _loading = false;

  @override
  void dispose() {
    _password.dispose();
    _confirm.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    if (!validateForm(context, _form)) return;
    setState(() => _loading = true);
    try {
      await Api.resetPassword(widget.mobile, widget.proof, enNum(_password.text));
      if (!mounted) return;
      final state = context.read<AppState>();
      toast(context, 'رمز جدید ذخیره شد');
      Navigator.of(context).popUntil((r) => r.isFirst);
      await state.onLoggedIn();
    } catch (e) {
      if (mounted) {
        toast(context, Api.error(e), error: true);
        setState(() => _loading = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    return MPScaffold(
      title: 'رمز عبور جدید',
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 440),
              child: Form(
                key: _form,
                child: Glass(
                  padding: const EdgeInsets.all(20),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Text(
                        'حساب ${faNum(widget.mobile)}',
                        textAlign: TextAlign.center,
                        style: const TextStyle(fontWeight: FontWeight.w800),
                      ),
                      const SizedBox(height: 16),
                      PasswordFields(password: _password, confirm: _confirm, label: 'رمز جدید'),
                      GradientButton(label: 'ذخیره و ورود', icon: Icons.check_rounded, loading: _loading, onPressed: _save),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

import 'package:pocketbase/pocketbase.dart';
import 'package:url_launcher/url_launcher.dart';

import '../services/api.dart';

/// Opens file [name] of record [r] in the phone's viewer / browser (with a current access token
/// for private files).
Future<void> openRecordFile(RecordModel r, String name) async {
  await Api.ensureFileToken();
  await launchUrl(Api.fileUrlByName(r, name), mode: LaunchMode.externalApplication);
}

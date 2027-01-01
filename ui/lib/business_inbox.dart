// SPDX-License-Identifier: AGPL-3.0-or-later
import 'package:flutter/material.dart';

class BusinessInbox extends StatelessWidget {
  const BusinessInbox({super.key, required this.openRoom});
  final VoidCallback openRoom;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Card(
      margin: const EdgeInsets.fromLTRB(16, 8, 16, 12),
      color: colors.secondaryContainer,
      child: ListTile(
        contentPadding: const EdgeInsets.all(12),
        leading: const Icon(Icons.storefront_outlined),
        title: const Text('Business inbox'),
        subtitle: const Text(
          'Staff and connected apps can read this chat. '
          'It is not end-to-end encrypted. Use test data only.',
        ),
        trailing: const Icon(Icons.chevron_right),
        onTap: openRoom,
      ),
    );
  }
}

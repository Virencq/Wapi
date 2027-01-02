import 'package:flutter/material.dart';
import 'package:flutter_contacts/flutter_contacts.dart';

abstract class PhoneContactActions {
  Future<void> create();
  Future<void> pickAndEdit();
}

class AndroidPhoneContactActions implements PhoneContactActions {
  const AndroidPhoneContactActions();

  @override
  Future<void> create() async {
    await FlutterContacts.native.showCreator();
  }

  @override
  Future<void> pickAndEdit() async {
    final contact = await FlutterContacts.native.showPicker();
    if (contact?.id != null) {
      await FlutterContacts.native.showEditor(contact!.id!);
    }
  }
}

/// Opens the Android system contacts UI. Nothing is uploaded or synchronized.
class WapiPhoneContactsButton extends StatelessWidget {
  const WapiPhoneContactsButton({
    super.key,
    this.actions = const AndroidPhoneContactActions(),
  });

  final PhoneContactActions actions;

  Future<void> _select(BuildContext context, String choice) async {
    try {
      if (choice == 'create') {
        await actions.create();
      } else {
        await actions.pickAndEdit();
      }
    } catch (_) {
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Could not open phone contacts.')),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) => PopupMenuButton<String>(
    tooltip: 'Phone contacts',
    icon: const Icon(Icons.contacts_outlined),
    onSelected: (choice) => _select(context, choice),
    itemBuilder: (_) => const [
      PopupMenuItem(value: 'create', child: Text('Add phone contact')),
      PopupMenuItem(value: 'edit', child: Text('Edit phone contact')),
    ],
  );
}

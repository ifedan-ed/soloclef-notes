package notify

// InboxStatusTypes are the notification types the inbox's Status tab lists
// and counts. Two readers must agree on them, which is why the list lives
// here, beside the writers of most of them, and nowhere else:
//
//   - the API's unread counts (soloclef_api/internal/notifications), which
//     the web's bell, the app's Inbox tab and the app's own icon badge show;
//   - the push sender (delivery), which puts the same number on the app's
//     icon in every push.
//
// When the two counted differently (the push counted every unread row, the
// app only these types), a push could leave a number on the icon that the
// app, once opened, never matched, and that no reading of the inbox could
// clear. One list makes the icon equal the number the person can see and
// read down to zero.
//
// connector_indexing and connector_deletion are written by the API and the
// worker, not here; the rest are this package's own types. A new type the
// inbox should show is added here, and both readers follow.
func InboxStatusTypes() []string {
	// A fresh slice each call, so no caller can change another's list.
	return []string{"connector_indexing", "connector_deletion", sourceType, studioType, automationType, mailType, appUpdateType}
}

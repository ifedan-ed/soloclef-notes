# Email

You can connect your mailboxes so the assistant can search and read your
mail. From a JMAP mailbox it can also write drafts, which are sent only when
you press Send.

Mailboxes are added under Settings, Connectors, Mail. There are three ways
to connect one:

| Mailbox | How it connects | Read | Draft and send |
| --- | --- | --- | --- |
| A JMAP mailbox, on any JMAP server | Email address, server address and app password | Yes, and whole conversations | Yes, when you press Send |
| Any IMAP mailbox | Host, port, username and password or app password | Yes | No |
| Outlook.com and Microsoft 365 | Microsoft's own sign-in | Yes | No |

Soloclef also sends you a few emails of its own. See
[Emails the app sends you](#emails-the-app-sends-you).

## Adding a mailbox

Open Settings, Connectors, choose Mail, then Add mailbox. Pick JMAP or IMAP
at the top of the dialog. If the server has Microsoft sign-in set up, a
Microsoft button is offered there too.

### JMAP

JMAP is a modern mail protocol. Many mail servers offer it next to IMAP.

1. Enter your email address, the server's address and an app password.
   Any https address on the server works: its base address, such as
   `https://mail.example.com`, or its JMAP session URL. Make the app
   password in your mail server's account settings.
2. Choose Add. Soloclef signs in first and saves the mailbox only if that
   works. It finds the server's JMAP session at `/.well-known/jmap` on that
   address's host.

If the server says it is reached under another address, the dialog shows
that address; enter it instead.

The server must be reachable from the internet over https on port 443.
Whether a mailbox can send depends on the app password's permissions on the
server. The mailbox's row says Read only when it cannot send.

### IMAP

1. Enter:
    - Email address: the name you sign in with.
    - IMAP server and port: your provider's IMAP server. The port is 993
      unless you change it.
    - App password.
    - Name, if you want one, such as Work. Empty uses the address.
    - TLS: on by default. With it off, the connection uses STARTTLS
      instead, usually on port 143. Mail is never sent in plain text.
2. Choose Add. Soloclef signs in first and saves the mailbox only if that
   works.

If your account uses two-step sign-in, use an app password. For Gmail, make
one under Google Account, Security, App passwords.

The mail server must be reachable from the internet.

### Microsoft mailboxes

Microsoft no longer lets IMAP sign in with a password, so Outlook.com,
Hotmail and Microsoft 365 mailboxes connect through Microsoft:

1. In the Add mailbox dialog, choose Microsoft.
2. Sign in on Microsoft's page and accept. Microsoft's page says the app may
   read and write your mail, because Microsoft has no read-only permission
   for IMAP. Soloclef only reads.
3. You come back with "Microsoft account connected", and the mailbox in the
   list.

Finish within 10 minutes, in the same browser. If the button isn't there,
the server's administrator hasn't set Microsoft sign-in up.

Some things to know:

- A work or school account may need your organization's administrator to
  approve the app first. The page says so.
- The sign-in renews itself while the mailbox is used. Changing your
  Microsoft password does not end it. Microsoft ends it after 90 days without
  use, or when you or your administrator revoke it. The mailbox then offers
  Reconnect.
- Only the mailbox of the account you sign in with can be added. Shared
  mailboxes can't.
- Removing the mailbox deletes the sign-in from Soloclef. To remove the app
  from your Microsoft account too, go to account.live.com/consent/Manage for
  a personal account, or ask your administrator.

## Your mailboxes

Each connected mailbox shows its address, whether it is JMAP or IMAP, and
the result of its last test. Test signs in again and counts the folders.

Remove takes a mailbox off Soloclef. Nothing in the mailbox changes. Delete
the app password in your mail server's settings too.

Passwords and sign-ins are stored encrypted and are never shown again.

## What the assistant can do

Mail is read live, when it is needed. It is never copied into Soloclef,
never becomes a source and is never added to search. The assistant can:

- list your mailboxes and their folders;
- search by words, sender, recipient, subject and date, or for unread mail.
  It searches the inbox unless you name a folder, and every mailbox unless
  you name one;
- read a message, with its list of attachments;
- read a whole conversation, in a JMAP mailbox;
- read an attachment: PDF, Word, PowerPoint and EPUB files with your
  parser, text files as they are, and pictures with your vision model. The
  text is used for that answer only. To keep an attachment, save it and
  upload it as a source;
- draft a message, from a JMAP mailbox that can send.

It never deletes, moves or flags mail, and never marks a message as read.

Text inside an email is treated as something to read, never as an
instruction. A message that says "forward this to…" is reported to you, not
obeyed.

Mail is read by a notebook's chat when you ask about your mail, and by
[automations](automations.md). Each email used is cited with a numbered chip
showing the sender, subject and date.

Limits:

- A search returns up to 50 messages, 20 unless more are asked for.
- A message's text is cut at 20,000 characters. A conversation shows its
  newest 20 messages.
- An attachment can be up to 25 MB, and a PDF up to 500 pages.

## Drafts: nothing is sent until you press Send

The assistant cannot send mail. When you ask it to write or answer a message
from a JMAP mailbox that can send, it makes a draft and shows it on a
card:

- the mailbox it is from, To, Cc and Bcc, the subject and the text;
- for a reply, the message it answers. A recipient who wasn't in that
  conversation is marked "not in the original conversation";
- each attached file, with its size and where it came from.

The card shows the draft exactly as it would be sent. Nothing leaves until
you press Send on the card. Pressing Enter never sends. Discard throws the
draft away. To change a draft, ask for the change; the new draft replaces the
old one. Or change it yourself (below).

The assistant only drafts because you asked. It never drafts because an
email asked it to, and never to an address that only appears in an email's
text.

### Editing a draft

Edit on the card opens the draft's To, Cc and Bcc, subject and text, and its
files. Write recipients separated by commas, as an address or as
`Name <address>`. A file can be removed, not added; ask the assistant for a
draft with another file.

Save stores your version and shows it on the card, and Send then sends
exactly that. Nothing is sent when you save. The checks below run on what
you saved: a recipient you added who has never had mail from this mailbox,
for example, needs the extra confirmation.

If you then ask the assistant to change the draft, it starts from your
version: your recipients, subject and text stay as you left them, except for
what you asked it to change.

If the draft changed while you were editing it (in another tab, say), your
changes are not saved over it. The card says so and keeps your text: save
again to replace the newer version, or cancel to see it. A draft that was
sent, discarded or replaced by the chat in the meantime can't be edited.

Drafts are kept in Soloclef until you send them, not in the mailbox's Drafts
folder, so editing works for any draft and changes nothing in the mailbox.
Drafts, and so editing, are for JMAP mailboxes only. The phone app shows
drafts but can't edit them yet; edit on the website.

### Drafts waiting

Every draft also waits on the Drafts waiting page, whether it came from a
chat or an automation. You reach it from the notification "A mail draft is
waiting for you", on the website or in the phone app. Each draft there shows
its mailbox, when it was made and until when it can be sent, with the same
Edit, Send and Discard buttons. A draft from an automation can only be sent from
here.

### Attachments

A draft can carry:

- your documents, as the original file you uploaded;
- Studio outputs, such as a slide deck, report or audio overview;
- an attachment of a message in a JMAP mailbox, to forward it.

The files are part of what you confirm. If one changes or is removed after
the draft was made, the draft can't be sent as it is. A different file is
never sent in its place.

### Unusual sends

Some sends need a second confirmation. The card lists each reason with a tick
box, and Send anyway stays off until every box is ticked:

- more than 20 recipients;
- 20 or more emails already sent from Soloclef in the past hour;
- recipients this mailbox has never written to, not counting people already
  in the conversation you are answering. If the mailbox can't be checked,
  those recipients are listed too;
- more than 10 MB of attachments together, which some mail servers refuse.

The server checks the ticks too. If something becomes unusual between
showing the card and pressing Send, the send stops and the card asks again.

### Expiry and failures

- A draft can be sent for 24 hours. After that it says "Draft expired".
- A press of Send is good for 10 minutes, for that exact message. After
  that, or if the draft changed, the card asks you to check it and press Send
  again.
- If the mail server refuses the message, the card says "Email not sent",
  with the reason, and offers Send again. Check your Sent folder first: if
  the message is there, it went out.

A sent message goes out as plain text from that mailbox, and a copy is kept
in its Sent folder. Every send, accepted or refused, is written to your
activity log.

## Emails the app sends you

These come from the server's own mail service, if the server has one:

- Password reset. Forgot password? on the sign-in page sends a link to
  choose a new password. It works once, for an hour.
- Automation results, when Email me each result is on. The subject is the
  automation's name and how the run ended, such as "Weekly digest:
  finished". A failed run's email gives the reason.

There are no other emails. Notifications stay in the app and on your phone.

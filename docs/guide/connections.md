# Connectors

Connectors link your account to other services: your files in Google Drive
and Hearth, your mailboxes, web search with Exa or Tavily, and MCP
servers. They are under Settings, Connectors. Each connection is yours alone,
and is used by all your notebooks, chats and automations.

The page groups them: Files (Google Drive and Hearth), Mail, Web search
(Exa and Tavily) and MCP servers. Each card shows one line of status and one
action; a connected card is marked Connected. Search at the top finds a
connector by name. Cards that depend on the server, such as Google Drive or
Hearth, appear only when the server has them set up.

Google Drive, Hearth and mail connections have an Enabled switch.
Switched off, a connection stays connected but nothing uses it, and it is
marked Off. Disconnect, in a connection's settings, removes it. Files you
already added from it stay in your library.

Every password, key and token you give a connector is stored encrypted and is
never shown again.

## Google Drive

1. Choose Connect on the Google Drive card. You can also connect from a
   notebook, under Add sources, From a connector.
2. Approve access on Google's page, in the same browser, within 10 minutes.

Soloclef can only see the files you pick in Google's picker and the files it
creates for you. The rest of your Drive stays out of reach. Pick files from a
notebook, as described in
[Notebooks and sources](notebooks-and-sources.md#google-drive-and-hearth).

Picked files are checked for changes once a day. You can change how often in
the connection's settings, from every few minutes to weekly. A file you delete
in Drive stays in your library and is no longer checked.

When you ask, the chat can also create a file in your Drive, or move one of
these files to the bin.

Disconnect removes Soloclef's access at Google. If Google doesn't confirm it,
the page says so; then remove the app under Security, Third-party
connections, in your Google Account.

## Hearth (WebDAV) connection

The Hearth (WebDAV) connection reaches your files, contacts, calendars and
notes on the server's Hearth. It speaks Nextcloud's protocols, so a server
set up with Nextcloud works the same way.

Choose Connect on the Hearth (WebDAV) connection card and sign in to Hearth
in the tab that opens. The page connects by itself once you grant access. Then pick files
from a notebook, as described in
[Notebooks and sources](notebooks-and-sources.md#google-drive-and-hearth).

Files from Hearth are copied once and don't stay in sync. When you ask,
the chat can also create files in your Hearth or move them to its bin.

The same connection lets the chat work with your contacts, your calendars
and the notes of the Notes app (if it is installed on your Hearth):

- Contacts: find people by name, email address, phone number or
  organisation; read one; add one; change one.
- Calendars: list them; read the events of a day, a week or any range;
  search events by title; read one; add, change and delete an event. Times
  are shown in your own time zone. A repeating event is listed occurrence by
  occurrence, and a change or deletion says whether it is for that occurrence
  only or every occurrence; the chat asks you when you didn't say.
- Notes: find notes by their title or text; read one; write one; change its
  title, category or text, or add text at its end.

Reading runs without asking, unless you marked the tool Ask first under Settings,
Agent permissions. Every change always waits for you to approve it,
whatever is marked there: creating a file, moving one to the bin, and any
change to a contact, an event or a note. A change to a contact, an event or
a note is shown on a card with each field as it is now and as it will be,
read from your Hearth at that moment. Approve or Reject it there. A change is made only to the version you saw: if the item
was changed in Hearth meanwhile, nothing is changed and the chat says so.
Nothing is deleted except an event you approved deleting; there is no tool
that deletes a contact or a note.

## Email

Mail adds mailboxes, by JMAP, IMAP or Microsoft sign-in, for the assistant
to read. See
[Email](email.md).

## Exa, Tavily and Browserbase

Exa and Tavily are web search services, and Browserbase is a cloud browser
for pages drawn by JavaScript. Each card says which key your account uses:
This server's key, Your key with its last characters, or Not set up.

The server may provide a key; it is never shown. You can also add your own:

1. Choose Manage. Get a key from Exa, Tavily or Browserbase links to the
   provider's key page. Browserbase also asks for your project id.
2. Paste the key and choose Save. The key is checked with the provider
   before it is saved, and stored encrypted.

Adding a key selects My own key. Where the server has a key, Manage lets you
switch between This server's key and My own key at any time. Replace key
swaps your key, and Remove deletes it.

Your calls use the key you chose and nothing else: if your own key is
refused, the search or page fails and says so, and is not tried on the
server's key.

The research box in a notebook can search with Exa or Tavily, and so can the
chat (switch it in its Tools menu) and your automations; the chat can open
pages in Browserbase. Your own key's cost is on your account with that
service.

## MCP servers

An MCP server gives the chat and your automations more tools: another app's
search, records or actions. You can bring any MCP server; its tools join the
chat's Tools menu. Choose Add MCP server and fill in:

- Name and Server URL.
- Transport: Streamable HTTP, which most servers use, or SSE, only if the
  server's instructions say so.
- Authentication:
    - None.
    - API key in a header: the header's name and the key.
    - Bearer token.
    - OAuth sign-in. After you enter the URL, the form checks how the server
      signs in. If it lets apps register themselves, nothing more is needed.
      If not, enter the Client ID you registered there, and the Client secret
      if there is one. OAuth is only offered when the server you use
      Soloclef on has it set up.
- Extra headers, if the server needs more than the authentication header, up
  to 20.

Test connection connects and lists the server's tools before you save. An
OAuth server is tested after you save it, once you have signed in on its own
page. Its settings later offer Sign in again. Removing the server also ends
that sign-in at the server.

A saved key or token shows as "Saved, ends in" its last four characters,
with Replace to change it. Saving without replacing it keeps the old one.

The server's address must be https on the standard port, with a public
domain name, not an IP address or a name that only works inside a network.
Local MCP servers that run as a program on your computer are not supported.

The chat uses a server's tools when you ask about what it holds, and cites
each result with a chip naming the app and the tool. In the chat's + menu,
MCP connectors lists your servers, and the Tools menu beside it has a switch
for each server and for each of its tools. Every tool runs without asking
unless you mark it Ask first under Settings, Agent permissions (see
[Chat and citations](chat-and-citations.md#ask-first)).

A server an administrator adds must be on the site's list of allowed hosts.

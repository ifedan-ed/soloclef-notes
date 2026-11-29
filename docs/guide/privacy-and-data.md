# Privacy and data

Soloclef runs on its owner's own server. Your files, notebooks, notes, chats
and Studio outputs are stored there. Some features need AI models or
services that run elsewhere; this page lists what goes where, so you can
choose.

## What stays on the server

- Your files and everything made from them.
- Files read by the Local parser. The file itself goes nowhere else.
- Your mail. It is read live from your mailbox when needed and never copied
  into Soloclef. An attachment the assistant reads is turned into text for
  that answer only.
- Your keys and passwords for connectors and model connections. They are
  stored encrypted and never shown again.
- Errors. The server as shipped sends no analytics anywhere. If the app
  fails in your browser, the error report goes to the server's own log.

## What goes to outside services

The server's models are reached through one model proxy that the server's
owner runs, so the owner decides which provider answers each job.

| When you… | What is sent | To |
| --- | --- | --- |
| Chat, or make a Studio output | Your question and the relevant passages from your sources | The provider behind the model in use. With a model from your own connection, that service. |
| Add a source | The source's text, in passages, to be indexed for search | The embedding model's provider |
| Choose a hosted parser | The whole file | The parser you chose: Datalab, LlamaParse or Unstructured |
| Turn on Vision | The pictures in the file | The vision model's provider |
| Make an audio or video overview | The script to be read aloud | The speech model's provider |
| Search for new sources | Your search words | The service you search: PubMed, arXiv, medRxiv and bioRxiv, or Exa or Tavily |
| Add a search result or a web page | The page's address | The site that serves it. The server fetches the page itself. |
| Use a tool of an MCP server you added | What the tool is given | That MCP server |
| Pick files from Google Drive or Nextcloud | Nothing extra. The server fetches only the files you picked. | Google or your Nextcloud |
| Let the assistant use your Nextcloud contacts, calendars or notes | What it reads of them, and what a change you approved writes | The model in use, and your Nextcloud |
| Let the assistant read your mail | The text of the messages and attachments it reads | The model in use, and the vision model for pictures |
| Press Send on a mail draft | The message as shown on the card | The JMAP mail server of that mailbox, which sends it |
| Connect an agent | Whatever the agent asks for, while API access is on | Your agent and its model provider |
| Get a push on your phone | A short title, such as "Slide deck ready", and at most the notebook's name | Apple for an iPhone, Google's Firebase Cloud Messaging for an Android phone |
| Get an email from Soloclef | The email, including an automation's full result | The server's mail service, then your own mail provider |
| Sign in with single sign-on | Your sign-in, after which the provider tells the server your email address | The server owner's single sign-on service |

If a file must not leave the server, use the Local parser and leave Vision
off. Asking about it still sends the relevant passages to a model.

## Who can see what

Everything in your account is yours alone. No other account can see it,
and your connections are used only by your own chats and automations.

A Studio output you share with a public link can be opened by anyone with
the link, until it expires or you revoke it. Chats, notebooks and sources
cannot be shared.

Agents and API keys can do what their key allows while API access is on: an
all-access key everything in your account, a limited key only the tools it was
given (see [Connect your agent](connect-your-agent.md)).

The assistant cannot send mail by itself. It can only prepare a draft, which
is sent when you press Send.

## Deleting your data

- Remove from notebook takes a source out of a notebook. The document stays
  in your library.
- Deleting a notebook deletes its chat and its Studio outputs. Your
  documents and notes stay.
- Delete chat history deletes a notebook's chat.
- Removing a mailbox removes it from Soloclef only. Nothing in the mailbox
  changes.
- Deleting your account, under Settings, Profile, erases everything the
  account owns. See
  [Account and security](account-and-security.md#deleting-your-account).

To ask for anything else to be deleted, write to the server's owner through
the contact page, at `/contact` on your server. On an error message, Report
Issue opens your own mail app with a report already written to that address;
nothing is sent until you send it.

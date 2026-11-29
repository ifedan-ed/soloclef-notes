# Chat and citations

Each notebook has a chat. It answers from the notebook's ticked sources and
shows where each part of an answer came from. When the sources don't answer,
it can search the web and the paper indexes with the tools you have switched
on, and says when something comes from outside the notebook. It does not read
your other notebooks.

When you ask about them, it can also use what you have connected: your
mailboxes, Google Drive, Nextcloud and MCP servers. The notebook's sources
still come first.

![An answer with a citation, and suggested follow-up questions](../images/screens/chat-answer.png)

## Asking

- Suggested questions appear while the chat is empty, and follow-up
  questions appear under the latest answer.
- Type @ to point a question at one or more of the notebook's sources.
- Type / to use one of your saved prompts.
- In the + menu, Upload files adds files to the notebook as sources, and
  Take a screenshot attaches a picture of your screen to the question.
- Tools, beside the + button, sets which tools the assistant may use. See
  [Tools](#tools).

You can switch to another tab while the answer is written. When you come
back, it is there in full.

## Citations

Answers carry numbered citations, 1, 2, 3, in the order each source first
appears. A source cited again keeps its number. The numbers stay the same
after a reload.

Click a number to see the passage it came from, with the passages around it.
Each passage shows its page in the original file, such as p. 12, and the one
that was cited is marked Cited chunk.

![The cited passage](../images/screens/chat-citation.png)

From there:

- Summary shows the source guide for the whole source.
- Open p. 12 opens the original PDF beside the chat at that page, with the
  cited text highlighted.

What the chat takes from your connections is cited too:

- A Google Drive or Nextcloud file gets a numbered citation that links to the
  file.
- An email gets a numbered chip with a mail icon. Hover it, or tap it on a
  phone, to see the sender, subject and date.
- An MCP server's result gets a chip naming the app and the tool.

Citations can be switched off for all your answers under Settings,
Instructions.

## Tools

Tools lists every tool the chat has, each with a switch. Switch on as many as
you like; the choice is kept in this browser for every message and every
notebook, so you set it once. You don't pick a tool for a message: the
assistant decides which of the tools that are on a question needs, and uses
them without being asked.

| Group | Tools |
| --- | --- |
| Your sources | Search your sources, add sources to the notebook |
| Web | Read web pages; Exa and Tavily web search and open pages in a browser (Browserbase), each listed once there is a key to use, the server's or your own |
| Research papers | PubMed, arXiv, bioRxiv and medRxiv |
| Assistant | Memory, figures, automations |
| Your connections | Each mailbox, Google Drive, Nextcloud and MCP server, with one switch for all its tools and a list of them |

In a notebook's chat the notebook's sources come first: the assistant
searches them before anything else and says when something in an answer
comes from outside the notebook. To keep a paper or a page, ask the chat to
add it to the notebook (see below), or add it from the Sources panel.

Reading a web page fetches it as it is. A page drawn by JavaScript reads as
empty that way; where the server has Browserbase, the assistant then opens it
in a cloud browser instead.

## What the chat can do

Besides answering, the chat can act on your library when you ask it to:

- add papers and web pages to the notebook's sources;
- write, edit and delete notes;
- create, rename, move and delete folders;
- make flashcards, quizzes, mind maps, reports, slide decks, spreadsheets,
  audio overviews and images;
- create or remove files in Google Drive and Nextcloud;
- draft an email from a JMAP mailbox, which you then send yourself (see
  [Email](email.md)).

Every change it makes to your notes and folders is listed under the answer's
… menu, where Undo turn reverses them.

### Adding sources from the chat

In a notebook's chat you can ask, for example, "search PubMed for recent
trials and add the two best to the notebook". The chat adds them itself:

- It takes up to 10 at a time, by PubMed id, DOI, arXiv id, PubMed Central id
  or web address.
- Papers (by id, or by their PubMed, PubMed Central, arXiv, doi.org, bioRxiv
  or medRxiv links) are added at once. Adding any other web page asks you
  first, every time: the card shows the address, and nothing is read until
  you approve it.
- A page's address is read without its query string or the part after `#`,
  unless you wrote that exact address in the conversation.
- A PubMed paper comes with its abstract, and with its full text when PubMed
  Central has an open copy. An arXiv paper is read from its PDF. A DOI that
  PubMed doesn't know is looked up among the bioRxiv and medRxiv preprints,
  then read from the publisher's page.
- A card under the answer lists each one: added, already a source, or not
  added and why. Click a source to open it in the Sources panel.
- New sources are read and indexed in the background, usually within a
  minute. The chat searches them as soon as they are ready, in the same
  answer if it is still working.

The chat may also add a paper on its own when an answer needs the full text
of one the notebook doesn't have. To approve each paper too, switch on Ask
first for add_sources under Settings, Agent permissions.

### What it makes goes to Studio

Anything the chat makes in a notebook (a report, a deck, a quiz, flashcards,
a mind map, a table, an infographic, a web page, a video or an audio
overview) is also listed in the notebook's Studio, where you can open,
rename and delete it like any other output. Pictures stay in the chat.

### Ask first

Every tool runs without asking, unless you switch on Ask first for it under
Settings, Agent permissions. A tool marked Ask first shows a card before it
runs:

- Approve runs it once.
- Edit lets you change what it was about to do, then Approve with edits.
- Always allow runs it and switches Ask first off for that tool. It is not
  offered for adding a web page, which asks every time.
- Reject stops it.

An email is never sent from the chat, whatever is set here. A draft waits for
you to press Send.

Drafting an email and drafting an automation are not on the list: each draft
already waits on its own card, where you press Send or Create, or discard it.

## Choosing the model

The picker beside the send button chooses the model for your messages.
Server default is the model the server answers with. You can also pick one of
your own models. See [Models](models.md).

## Configure chat

Configure chat, in the notebook's menu, sets how this notebook's answers are
written:

- Conversational goal: Default, Learning guide, which helps you understand
  step by step instead of only giving answers, or Custom, with your own
  instructions.
- Response length: Default, Longer or Shorter.

Your standing instructions apply too. See
[Memory and instructions](memory-and-instructions.md).

## Keeping answers

Hover an answer to use its buttons:

- Copy answer puts it on the clipboard with its formatting. Headings, lists,
  tables and code paste as they look, and maths as readable text. Citations
  become [1], [2], and a Sources list at the end says what each number points
  to.
- Download as PDF saves the answer as a PDF: your question as its title, the
  date, maths drawn as formulas (chemical equations written with `\ce{}`
  too), the charts and diagrams the answer drew, in place, and the numbered
  sources at the end. Each [1] in the text links to its source in the list.
  A comparison table the answer drew is set as a table. Pages the answer
  read and sources it added are named in a line. Pictures linked in the
  answer are named with their address rather than downloaded, and a Mermaid
  diagram is printed as its source.
- Download as Markdown, in the answer's … menu, saves the copied text as a
  Markdown file.
- Save to note keeps the answer as a note in this notebook. See
  [Notes](notes.md).
- Regenerate response, on the latest answer, asks again and replaces the old
  answer.

Delete chat history, in the notebook's menu, deletes the notebook's chat.
Chats are private and cannot be shared.

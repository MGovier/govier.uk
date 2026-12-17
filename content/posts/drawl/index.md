---
title: Drawl, a game about drawing badly
date: 2026-12-17
description: Drawl is a free drawing telephone game you can play with friends at drawl.govie.rs. Here's why you should, and roughly how it's made.
---

This is the story of a person who clicked on a blog post.

You arrived here, perhaps on purpose, and saw the word "Drawl". You didn't know
what Drawl was. That's fine. Very few people do, which is why this post exists.

## So what is Drawl?

[Drawl](https://drawl.govie.rs) is a drawing telephone game. Everyone gets a
secret word and draws it. The drawing gets passed along, and the next person
guesses what it is. Then someone draws _that_ guess. And so on, until "a cat in
a hat" has become "tax returns" and nobody can explain how.

At the end, every chain is revealed one step at a time. You vote for the chains
that somehow survived, and for your favourite drawing. Points are awarded.
Points don't matter. You will want them anyway.

Up to eight people can play, and you get sixty seconds a turn. That isn't
enough time. That's the point.

## The part where you play it

Now, you could close this tab. Many would. They'd go back to their inbox, and
their inbox would be exactly as they left it.

Or you could go to [drawl.govie.rs](https://drawl.govie.rs), start a game, and
send the five-letter code to some friends.

You're still reading. Interesting. The link was right there. Twice.

Not enough friends? Add a bot or two. The bots draw with an AI image model, and
they're told to draw like someone rushing a sketch with a wobbly marker. There
is a commit in the history that just says "make AI worse". It's the best commit
in the project.

One small catch: games can only be started from the UK, five a day, because the
bots cost real money. Your friends can join from anywhere.

## How it's made

Since you insist on staying:

- **The server** is written in Go. It runs the rounds, the timers and the
  scoring.
- **Each player** holds one WebSocket open, so drawings and guesses arrive the
  moment they're sent.
- **The front end** is React and TypeScript, built with Vite. You draw on an
  HTML canvas.
- **The bots** use two OpenAI models: one to draw, and one to look at drawings
  and guess. The guesser is encouraged to be cheeky.
- **It's hosted** on Fly.io in London, behind Cloudflare.

There's no database and no accounts. Games live in memory, and when one ends,
it's gone forever. Much like that drawing of a horse that everyone agreed was a
dog.

## The end

And so you reached the bottom of the blog post. You could scroll back up and
read it again, hoping for a different ending. It will be the same ending.

Or you could [go and play Drawl](https://drawl.govie.rs).

The choice, as always, is yours.

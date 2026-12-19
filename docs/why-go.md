# Why this server is written in Go

The game was first brought back to life with a research server written in Python. That server is great
for investigation: it records everything, checks every answer against what was observed, and stops at
the first surprise. It is also slow to start (minutes), needs Python installed, and is full of research
machinery that players do not need.

For a server that players run every day, and that other people will keep alive after the original
authors move on, we wanted:

- **Nothing to install.** One file you double-click, on Windows, macOS or Linux.
- **Instant start and a small footprint.** On the same computer, the first version starts in under a
  second and uses about 12 MB of memory. The research server took about five minutes to get ready and
  about 200 MB.
- **Code that is easy to read and hard to break.** Go is a small language with one standard way of
  formatting, a strong standard library (web server, JSON, files, time zones) and a compiler that catches
  many mistakes before anything runs.
- **A door to a phone-only version.** Go can build the same rules for Android, including the older 32-bit
  phones the game needs. If the community ever wants the server to run on the phone itself, without a
  computer, the code does not have to be rewritten. See [without-a-computer.md](without-a-computer.md).

## What else was considered

| Option | Why not |
|---|---|
| Keep Python | Players would need Python installed, and the research code would need a full clean-up anyway. Running Python inside the 32-bit game on a phone is also hard. |
| PHP, like the original servers | It would feel authentic, but players would need a PHP setup, and PHP has no practical path to running on a phone. |
| Kotlin or Java | Excellent on Android, but on a computer it needs a Java runtime installed. |
| Rust | Very fast and safe, but harder for casual contributors to pick up. Speed is not the problem here. |

The research server is not thrown away: it remains the reference for how each request must be answered,
and its recorded answers are used to test the new code piece by piece.

# Record a conversation in the room

You can record a conversation that happens without a session, for example in a meeting room, and
import it later. The client tells you from the others by your [voice print](voice-print.md), so
make one first.

1. Ask everyone present whether they agree to the recording.
2. Start the recording. The client asks you to confirm that everyone agreed:

   ```sh
   office record workshop.json --title "Workshop with the customer"
   ```

   Every sentence appears on the terminal with its speaker. You are the speaker with your
   registered name. The others are `Speaker 1`, `Speaker 2` and so on, in the order in which they
   first speak.
3. Press Ctrl+C to end the recording. The client still transcribes what it heard before.
4. Open `workshop.json`. Give the speakers their real names in `participants[].name`. If one
   person became two speakers, change `speaker` in their utterances to one ID and remove the
   other participant.
5. Import the file:

   ```sh
   office session import workshop.json --session workshop
   ```

The audio stays in memory, one sentence at a time, and is never written. The file holds only the
text, the speakers and the times, and only you can read it. Telling voices apart is a guess: check
the speakers before you import. `office help record` lists all options.

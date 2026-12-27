import { describe, expect, it } from 'vitest';
import { archiveOnMachine } from './machine-archive';

const SAME = '{"result":{"pane":{"cwd":"/code/app"}}}';

/** Archives box/t7 with an Alma on box that answers look, then archive (an Error: not connected). */
async function archive(look: string | Error, there: string | Error = new Error('asked to archive'), address = 'box/t7') {
    const lines: string[] = [];
    const exec = async (_machine: string, line: string) => {
        lines.push(line);
        const out = line.endsWith('/api/herdr/archive') ? there : look;
        if (out instanceof Error) throw out;
        return { code: out ? 0 : 7, stdout: Buffer.from(out) };
    };
    const said = await archiveOnMachine(exec, address, async () => '/code/app').catch((err: Error) => err.message);
    return { said, lines };
}

describe('archiving a chat on another computer', () => {
    it('is done by the Alma there', async () => {
        const { said, lines } = await archive(SAME, '{"chat":{"id":"a-1"}}');
        expect(said).toEqual({ id: 'a-1' });
        expect(lines[1]).toBe(
            'curl -s --noproxy "*" -m 25 -H "Content-Type: application/json" -d "{\\"pane\\":\\"hc:t7\\"}" http://127.0.0.1:23001/api/herdr/archive'
        );
    });

    it.each([
        ['not connected', new Error('not connected'), "The chat stays open: box can't be reached (not connected)."],
        ['not running', '', "The chat stays open: Alma on box didn't answer. Open it there and try again."],
        ['another chat', '{"result":{"pane":{"cwd":"/x"}}}', 'The chat stays open: Alma on box shows another chat in its place.'],
        ['no such chat', '{"error":{"message":"it has ended"}}', 'The chat stays open: box says: it has ended.'],
    ])('is not asked for when the look fails: %s', async (_name, look, want) => {
        const { said, lines } = await archive(look);
        expect(said).toBe(want);
        expect(lines).toHaveLength(1);
    });

    it('says why when the Alma there would not, or did not say', async () => {
        expect((await archive(SAME, '<pre>Cannot POST</pre>')).said).toBe(
            "The chat stays open: Alma on box can't archive chats for other computers. Update it there."
        );
        expect((await archive(SAME, '{"error":{"message":"no session"}}')).said).toBe('The chat stays open: box says: no session.');
        expect((await archive(SAME, new Error('cut off'))).said).toBe(
            "box didn't confirm that the chat was archived. If it left the list, it is in the past chats there."
        );
    });

    it('puts no odd address in a shell line', async () => {
        const { said, lines } = await archive(SAME, SAME, 'box/t7";x');
        expect(said).toBe("The chat stays open: its address on box can't be read.");
        expect(lines).toEqual([]);
    });
});

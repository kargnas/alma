/**
 * Archiving a chat that lives on another of hc's machines: the Alma there
 * archives it, on its own list, so it opens again on that computer. It is
 * asked through machine.exec with one curl line that a POSIX shell and
 * Windows' cmd read the same way (Go: machine_archive.go).
 */
import type { ArchivedChat } from './archive';
import { HerdrRpcError } from './client';
import { machineOf, type MachineExec } from './core-machine';
import { coreId } from './core-snapshot';

const LOOK_S = 8;
const ARCHIVE_S = 25;

interface AlmaAnswer {
    error?: { message?: string };
    result?: { pane?: { cwd?: string | null } };
    chat?: ArchivedChat;
}

/**
 * The line that posts body to route of the Alma on the computer it runs on.
 * body holds no character a shell reads in double quotes but the quotes
 * themselves.
 */
export function machineAlmaLine(route: string, body: object, timeoutS: number): string {
    return `curl -s --noproxy "*" -m ${timeoutS} -H "Content-Type: application/json" -d "${JSON.stringify(body).replace(/"/g, '\\"')}" http://127.0.0.1:23001${route}`;
}

/** Posts body to the Alma on machine: its answer (null when it isn't JSON); throws why there was none. */
async function askMachineAlma(exec: MachineExec | null, machine: string, route: string, body: object, timeoutS: number): Promise<AlmaAnswer | null> {
    if (!exec) throw new Error('herdr-core is not running');
    const res = await exec(machine, machineAlmaLine(route, body, timeoutS), timeoutS + 2).catch(err => {
        throw new Error(`${machine} can't be reached (${err instanceof Error ? err.message : err})`);
    });
    if (res.code !== 0) throw new Error(`Alma on ${machine} didn't answer. Open it there and try again`);
    try {
        return JSON.parse(res.stdout.toString('utf8')) as AlmaAnswer | null;
    } catch {
        return null;
    }
}

/**
 * Archives the chat at address (box/t7) on the computer it lives on. The
 * Alma there is first asked for the chat: one that shows another folder
 * under that id runs on another herdr-core (another user's, say), and would
 * close somebody else's chat. folderHere is the chat's folder as this
 * computer's herdr-core has it now.
 */
export async function archiveOnMachine(exec: MachineExec | null, address: string, folderHere: () => Promise<string | null>): Promise<ArchivedChat> {
    const machine = machineOf(address) ?? '';
    const id = address.slice(machine.length + 1);
    const staysOpen = (why: string) => new HerdrRpcError('other_computer', `The chat stays open: ${why}.`);
    const wanted = <T>(answer: AlmaAnswer | null, value: T | null | undefined): T => {
        if (answer?.error?.message) throw staysOpen(`${machine} says: ${answer.error.message}`);
        if (!value) throw staysOpen(`Alma on ${machine} can't archive chats for other computers. Update it there`);
        return value;
    };
    if (!/^[A-Za-z0-9_-]+$/.test(id)) throw staysOpen(`its address on ${machine} can't be read`);
    const here = await folderHere();
    const there = await askMachineAlma(exec, machine, '/api/herdr/rpc', { method: 'pane.get', params: { pane_id: coreId(id) } }, LOOK_S).catch(err => {
        throw staysOpen(err.message);
    });
    if ((wanted(there, there?.result?.pane).cwd ?? null) !== here) throw staysOpen(`Alma on ${machine} shows another chat in its place`);
    const answer = await askMachineAlma(exec, machine, '/api/herdr/archive', { pane: coreId(id) }, ARCHIVE_S).catch(() => {
        throw new HerdrRpcError('other_computer', `${machine} didn't confirm that the chat was archived. If it left the list, it is in the past chats there.`);
    });
    return wanted(answer, answer?.chat);
}

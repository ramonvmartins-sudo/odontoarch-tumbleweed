import {ClinicHours} from './settings';
import {Appointment} from './appointments';
import {startOfDay, toLocalISO} from './dateUtils';

export interface Slot {
    startAt: string;
    endAt: string;
}

export interface SlotBucket extends Slot {
    appointments: Appointment[];
}

export function minutesFromTime(hhmm: string): number {
    const [h, m] = hhmm.split(':').map(Number);
    return h * 60 + m;
}

export function timeFromMinutes(minutes: number): string {
    const h = Math.floor(minutes / 60);
    const m = minutes % 60;
    return `${h.toString().padStart(2, '0')}:${m.toString().padStart(2, '0')}`;
}

// Gera os horários do dia a partir do expediente configurado, pulando
// qualquer slot que sobreponha o horário de almoço.
export function generateSlots(day: Date, hours: ClinicHours): Slot[] {
    const start = minutesFromTime(hours.startTime);
    const end = minutesFromTime(hours.endTime);
    const lunchStart = minutesFromTime(hours.lunchStart);
    const lunchEnd = minutesFromTime(hours.lunchEnd);
    const duration = Math.max(1, hours.slotDurationMinutes);

    const slots: Slot[] = [];
    for (let m = start; m + duration <= end; m += duration) {
        if (m < lunchEnd && m + duration > lunchStart) continue;
        const slotStart = startOfDay(day);
        slotStart.setMinutes(m);
        const slotEnd = new Date(slotStart);
        slotEnd.setMinutes(slotEnd.getMinutes() + duration);
        slots.push({startAt: toLocalISO(slotStart), endAt: toLocalISO(slotEnd)});
    }
    return slots;
}

// Encaixa cada consulta no slot cujo intervalo [start do slot, start do
// próximo slot) contém o início da consulta — consultas que não caem em
// nenhum slot (fora do expediente configurado, ex: dados antigos ou
// exceções) voltam em `outside` para nunca sumirem da tela.
export function bucketAppointments(slots: Slot[], appointments: Appointment[]): {
    buckets: SlotBucket[]; outside: Appointment[];
} {
    const buckets: SlotBucket[] = slots.map((s) => ({...s, appointments: []}));
    const outside: Appointment[] = [];

    for (const appt of appointments) {
        const idx = buckets.findIndex((b, i) => {
            const nextStart = i + 1 < buckets.length ? buckets[i + 1].startAt : b.endAt;
            return appt.startAt >= b.startAt && appt.startAt < nextStart;
        });
        if (idx === -1) outside.push(appt);
        else buckets[idx].appointments.push(appt);
    }
    return {buckets, outside};
}

export function nextFreeSlot(buckets: SlotBucket[]): Slot | null {
    return buckets.find((b) => b.appointments.length === 0) ?? null;
}

// Conversão entre telefone (dígitos, com DDI) e JID do WhatsApp. A
// normalização "de verdade" (variação do 9º dígito brasileiro, etc.)
// acontece do lado Go (internal/whatsapp), que é quem casa telefone com
// paciente — aqui só cuidamos do formato exigido pela biblioteca Baileys.

export function phoneToJid(phone: string): string {
    const digits = phone.replace(/\D/g, '');
    return `${digits}@s.whatsapp.net`;
}

export function jidToPhone(jid: string): string {
    return jid.split('@')[0].split(':')[0];
}

export function isIndividualJid(jid: string): boolean {
    return jid.endsWith('@s.whatsapp.net');
}

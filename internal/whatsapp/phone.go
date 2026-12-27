package whatsapp

import (
	"regexp"
	"strings"
)

var nonDigits = regexp.MustCompile(`\D`)

// canonicalPhoneKey normaliza um telefone só para fins de comparação: mantém
// apenas dígitos, remove o DDI 55 e remove o 9º dígito do celular quando
// presente. Isso faz "11987654321", "1187654321" e "+55 11 98765-4321"
// baterem entre si — a ambiguidade real de qual formato o WhatsApp usa é
// resolvida do lado do sidecar via onWhatsApp (ver whatsapp-sidecar/src/whatsapp.ts),
// aqui só precisamos de uma chave estável para casar paciente com conversa.
func canonicalPhoneKey(raw string) string {
	digits := nonDigits.ReplaceAllString(raw, "")
	if digits == "" {
		return ""
	}
	if strings.HasPrefix(digits, "55") && len(digits) > 11 {
		digits = digits[2:]
	}
	if len(digits) == 11 && digits[2] == '9' {
		digits = digits[:2] + digits[3:]
	}
	return digits
}

// digitsWithCountryCode normaliza para o formato enviado ao sidecar: DDI 55
// + o restante dos dígitos, sem tentar adivinhar o 9º dígito (o sidecar
// resolve isso consultando o próprio WhatsApp).
func digitsWithCountryCode(raw string) string {
	digits := nonDigits.ReplaceAllString(raw, "")
	if !strings.HasPrefix(digits, "55") {
		digits = "55" + digits
	}
	return digits
}

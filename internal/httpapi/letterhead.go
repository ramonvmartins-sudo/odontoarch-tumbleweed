package httpapi

import (
	"odontoarch/internal/auth"
	"odontoarch/internal/pdf"
)

// currentLetterhead monta o papel timbrado (logo + marca d'água) a partir
// da configuração da clínica, usado por todo PDF gerado pelo app — vazio
// (sem efeito nenhum) enquanto nenhuma logo tiver sido configurada.
func (h *Handler) currentLetterhead() pdf.Letterhead {
	path, err := h.deps.Settings.GetLogoPath()
	if err != nil {
		return pdf.Letterhead{}
	}
	return pdf.Letterhead{LogoPath: path}
}

// professionalDisplayName prefere o nome completo cadastrado no perfil do
// usuário (ver internal/auth.UserProfile) para o cabeçalho dos documentos;
// cai pro username só enquanto o perfil não tiver sido preenchido.
func professionalDisplayName(u auth.User) string {
	if u.FullName != "" {
		return u.FullName
	}
	return u.Username
}

// issuingProfessional busca o perfil de quem emitiu um atestado/receituário
// — retorna um auth.User vazio (sem quebrar a geração do PDF) se o usuário
// tiver sido removido ou o registro não tiver um emissor associado.
func issuingProfessional(authSvc *auth.Service, issuedBy string) auth.User {
	if issuedBy == "" {
		return auth.User{}
	}
	user, err := authSvc.GetUser(issuedBy)
	if err != nil {
		return auth.User{}
	}
	return user
}

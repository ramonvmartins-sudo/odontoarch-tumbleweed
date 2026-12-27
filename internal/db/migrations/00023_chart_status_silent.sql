-- +goose Up

-- status_silent marca uma entrada do odontograma cujo campo `status` não é
-- um fato clínico novo a registrar (ex: colar um bracket só é feito num
-- dente hígido, então concluir a colagem limpa a marcação "planejado" da
-- face pra "hígido" sem que isso seja uma decisão do dentista digna de
-- aparecer no histórico). O status ainda vale normalmente para o estado
-- atual do odontograma (CurrentStatus) — só as telas de histórico (Por
-- visita e Por episódio) ignoram o status dessas entradas. Quando a mesma
-- entrada também tem bracket_status preenchido, esse valor continua
-- aparecendo no histórico normalmente: a flag afeta só o campo status,
-- nunca a entrada inteira.
ALTER TABLE chart_entries ADD COLUMN status_silent INTEGER NOT NULL DEFAULT 0;

-- +goose Down

ALTER TABLE chart_entries DROP COLUMN status_silent;

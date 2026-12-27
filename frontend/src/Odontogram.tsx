import {ChartEntry, Surface, WHOLE_TOOTH, toothKey, statusColors, bracketStatusColors} from './lib/chart';
import {ImplantEntry, ImplantPointId, implantPointLabels, implantPointOrder} from './lib/implants';

const UPPER_TEETH = [18, 17, 16, 15, 14, 13, 12, 11, 21, 22, 23, 24, 25, 26, 27, 28];
const LOWER_TEETH = [48, 47, 46, 45, 44, 43, 42, 41, 31, 32, 33, 34, 35, 36, 37, 38];

const TOOTH_SIZE = 38;
const GAP_X = 6;
const MID_GAP = 16;
const ROW_GAP = 34;
const LABEL_MARGIN = 26;
// Espaço extra acima/abaixo das arcadas para caber os pontos clicáveis de
// mini-implante (ver IMPLANT_POINT_LAYOUT), que não pertencem a nenhum dente.
const TOP_PAD = 20;
const BOTTOM_PAD = 20;

function toothX(indexInRow: number): number {
    return indexInRow * (TOOTH_SIZE + GAP_X) + (indexInRow >= 8 ? MID_GAP : 0);
}

interface OdontogramProps {
    current: Record<string, ChartEntry>;
    selectedTooth: number | null;
    selectedSurface: Surface | null;
    // Modo de seleção múltipla: quando ativo, o destaque visual passa a
    // seguir selectedKeys (um toothKey por dente/face escolhido) em vez de
    // selectedTooth/selectedSurface — quem decide o que fazer com o clique
    // (substituir vs. alternar no conjunto) é o componente pai.
    multiSelectMode?: boolean;
    selectedKeys?: Set<string>;
    // Dente:face com alterações ainda não salvas (staged) — ver "Salvar
    // intervenções" em ProntuarioOdontograma.tsx. Puramente visual: contorno
    // tracejado âmbar em vez do azul/cinza padrão.
    pendingKeys?: Set<string>;
    onSelectFace: (tooth: number, surface: Surface) => void;
    // Pontos de mini-implante ortodôntico — opcional; quando omitido, os
    // pontos não são desenhados (usado por telas somente-leitura como o
    // Resumo do prontuário, que ainda não precisa deles).
    implantCurrent?: Partial<Record<ImplantPointId, ImplantEntry>>;
    selectedImplantPoint?: ImplantPointId | null;
    pendingImplantPoints?: Set<ImplantPointId>;
    onSelectImplantPoint?: (pointId: ImplantPointId) => void;
    // Ponto central, não ligado a nenhum dente — pra orçar procedimentos do
    // paciente sem selecionar um dente (ex: manutenção, consulta). Opcional,
    // mesmo padrão dos pontos de mini-implante: omitido em telas somente-leitura.
    isGeneralPointSelected?: boolean;
    isGeneralPointPending?: boolean;
    onSelectGeneralPoint?: () => void;
}

type Position = 'top' | 'right' | 'bottom' | 'left';

function Odontogram({
    current, selectedTooth, selectedSurface, multiSelectMode, selectedKeys, pendingKeys, onSelectFace,
    implantCurrent, selectedImplantPoint, pendingImplantPoints, onSelectImplantPoint,
    isGeneralPointSelected, isGeneralPointPending, onSelectGeneralPoint,
}: OdontogramProps) {
    const width = toothX(15) + TOOTH_SIZE;
    const upperY = LABEL_MARGIN + 8 + TOP_PAD;
    const lowerY = upperY + TOOTH_SIZE + ROW_GAP;
    const upperNumbersY = upperY + TOOTH_SIZE + 14;
    const lowerNumbersY = lowerY + TOOTH_SIZE + 14;
    const height = lowerNumbersY + LABEL_MARGIN + BOTTOM_PAD;

    const midX = (toothX(7) + TOOTH_SIZE + toothX(8)) / 2;
    const midY = upperY + TOOTH_SIZE + ROW_GAP / 2;
    const leftEdge = toothX(0) - 8;
    const rightEdge = toothX(15) + TOOTH_SIZE + 8;

    function xBetween(i: number, j: number): number {
        return (toothX(i) + TOOTH_SIZE + toothX(j)) / 2;
    }

    // Posições fixas dos 7 pontos de mini-implante — aproximadas (o
    // odontograma não é um desenho anatômico exato), colocadas numa faixa
    // acima da arcada superior e outra abaixo da inferior para não competir
    // por espaço com dentes/números. Interradiculares ficam alinhados à
    // mesma coluna nas duas arcadas (entre o 2º pré-molar e o 1º molar);
    // retromolares ficam nas extremidades da arcada inferior.
    const implantPointLayout: Record<ImplantPointId, {x: number; y: number}> = {
        mi_sup_interrad_d: {x: xBetween(2, 3), y: 8},
        mi_sup_interrad_e: {x: xBetween(12, 13), y: 8},
        mi_palatina: {x: midX, y: 8},
        mi_inf_interrad_d: {x: xBetween(2, 3), y: height - 8},
        mi_inf_interrad_e: {x: xBetween(12, 13), y: height - 8},
        // leftEdge/rightEdge ficam fora do viewBox (toothX(0)=0, então
        // leftEdge=-8) — usados só pro fundo do quadrante/linha divisória,
        // que toleram ficar levemente cortados; os pontos clicáveis
        // precisam ficar dentro, então usamos um recuo positivo.
        mi_retromolar_d: {x: 10, y: height - 8},
        mi_retromolar_e: {x: width - 10, y: height - 8},
    };

    function faceStatus(tooth: number, surface: Surface) {
        return current[toothKey(tooth, surface)]?.status ?? 'higido';
    }

    function isPending(tooth: number, surface: Surface) {
        return pendingKeys?.has(toothKey(tooth, surface)) ?? false;
    }

    function renderTooth(tooth: number, indexInRow: number, y: number, arch: 'upper' | 'lower') {
        const x = toothX(indexInRow);
        const cx = x + TOOTH_SIZE / 2;
        const cy = y + TOOTH_SIZE / 2;
        const r = TOOTH_SIZE * 0.26;

        const wholeEntry = current[toothKey(tooth, WHOLE_TOOTH)];
        const isMissing = wholeEntry?.status === 'ausente';
        const bracket = wholeEntry?.bracketStatus;
        const isToothSelected = selectedTooth === tooth;

        function isFaceSelected(surface: Surface) {
            if (multiSelectMode) return selectedKeys?.has(toothKey(tooth, surface)) ?? false;
            return isToothSelected && selectedSurface === surface;
        }

        function strokeFor(surface: Surface) {
            if (isFaceSelected(surface)) return {stroke: '#facc15', strokeWidth: 3};
            if (isPending(tooth, surface)) return {stroke: '#f59e0b', strokeWidth: 2.5, strokeDasharray: '3,2'};
            return {stroke: '#1b2636', strokeWidth: 1.2};
        }

        // Vestibular fica do lado externo à boca (acima na arcada superior,
        // abaixo na inferior); mesial sempre aponta para a linha média do
        // arco — como os arrays vão do dente mais distal ao mais mesial em
        // cada quadrante, mesial é a direita nos primeiros 8 e a esquerda
        // nos últimos 8.
        const vestibularPos: Position = arch === 'upper' ? 'top' : 'bottom';
        const mesialPos: Position = indexInRow < 8 ? 'right' : 'left';

        const positionSurface: Record<Position, Exclude<Surface, ''>> = {
            top: vestibularPos === 'top' ? 'vestibular' : 'lingual',
            bottom: vestibularPos === 'bottom' ? 'vestibular' : 'lingual',
            left: mesialPos === 'left' ? 'mesial' : 'distal',
            right: mesialPos === 'right' ? 'mesial' : 'distal',
        };

        const tl = `${x},${y}`;
        const tr = `${x + TOOTH_SIZE},${y}`;
        const br = `${x + TOOTH_SIZE},${y + TOOTH_SIZE}`;
        const bl = `${x},${y + TOOTH_SIZE}`;
        const center = `${cx},${cy}`;

        const triangles: {pos: Position; points: string}[] = [
            {pos: 'top', points: `${tl} ${tr} ${center}`},
            {pos: 'right', points: `${tr} ${br} ${center}`},
            {pos: 'bottom', points: `${br} ${bl} ${center}`},
            {pos: 'left', points: `${bl} ${tl} ${center}`},
        ];

        const diamondPoints = `${cx},${cy - r} ${cx + r},${cy} ${cx},${cy + r} ${cx - r},${cy}`;

        return (
            <g key={tooth}>
                {isMissing ? (
                    <g style={{cursor: 'pointer'}} onClick={() => onSelectFace(tooth, WHOLE_TOOTH)}>
                        <rect
                            x={x} y={y} width={TOOTH_SIZE} height={TOOTH_SIZE} rx={6}
                            fill={statusColors.ausente}
                            {...strokeFor(WHOLE_TOOTH)}
                        />
                        <line x1={x + 5} y1={y + 5} x2={x + TOOTH_SIZE - 5} y2={y + TOOTH_SIZE - 5}
                            stroke="#dc2626" strokeWidth={3.5} strokeLinecap="round" />
                        <line x1={x + TOOTH_SIZE - 5} y1={y + 5} x2={x + 5} y2={y + TOOTH_SIZE - 5}
                            stroke="#dc2626" strokeWidth={3.5} strokeLinecap="round" />
                    </g>
                ) : (
                    <>
                        {triangles.map(({pos, points}) => {
                            const surface = positionSurface[pos];
                            return (
                                <polygon
                                    key={pos}
                                    points={points}
                                    fill={statusColors[faceStatus(tooth, surface)]}
                                    style={{cursor: 'pointer'}}
                                    onClick={() => onSelectFace(tooth, surface)}
                                    {...strokeFor(surface)}
                                />
                            );
                        })}
                        <polygon
                            points={diamondPoints}
                            fill={statusColors[faceStatus(tooth, 'oclusal')]}
                            style={{cursor: 'pointer'}}
                            onClick={() => onSelectFace(tooth, 'oclusal')}
                            {...strokeFor('oclusal')}
                        />
                    </>
                )}
                {bracket && (
                    <circle
                        cx={x + TOOTH_SIZE - 5} cy={y + 5} r={4}
                        fill={bracketStatusColors[bracket]}
                        stroke="#0f172a" strokeWidth={1}
                    />
                )}
                <text x={cx} y={y + TOOTH_SIZE + 14} textAnchor="middle" fontSize={11} fill="#94a3b8">
                    {tooth}
                </text>
            </g>
        );
    }

    function renderImplantPoint(pointId: ImplantPointId) {
        const {x, y} = implantPointLayout[pointId];
        const entry = implantCurrent?.[pointId];
        const isSelected = selectedImplantPoint === pointId;
        const isPointPending = pendingImplantPoints?.has(pointId) ?? false;
        const fill = entry?.status === 'colocado' ? '#22c55e' : entry?.status === 'planejado' ? '#f59e0b' : '#475569';
        const stroke = isSelected ? '#facc15' : isPointPending ? '#f59e0b' : '#0f172a';
        const strokeWidth = isSelected ? 3 : isPointPending ? 2.5 : 1.2;
        const strokeDasharray = !isSelected && isPointPending ? '3,2' : undefined;

        return (
            <circle
                key={pointId}
                cx={x} cy={y} r={7}
                fill={fill}
                stroke={stroke}
                strokeWidth={strokeWidth}
                strokeDasharray={strokeDasharray}
                style={{cursor: onSelectImplantPoint ? 'pointer' : 'default'}}
                onClick={() => onSelectImplantPoint?.(pointId)}
            >
                <title>{implantPointLabels[pointId]}{entry ? ` — ${entry.status}` : ''}</title>
            </circle>
        );
    }

    // Ponto "sem dente" fica bem no centro, onde as duas linhas divisórias se
    // cruzam — de propósito, não pertence a nenhum quadrante/dente, pra
    // deixar claro visualmente que é um procedimento do paciente como um
    // todo. Formato de losango (em vez de círculo, como os de mini-implante)
    // pra não ser confundido com eles.
    function renderGeneralPoint() {
        const r = 8;
        const points = `${midX},${midY - r} ${midX + r},${midY} ${midX},${midY + r} ${midX - r},${midY}`;
        const stroke = isGeneralPointSelected ? '#facc15' : isGeneralPointPending ? '#f59e0b' : '#0f172a';
        const strokeWidth = isGeneralPointSelected ? 3 : isGeneralPointPending ? 2.5 : 1.2;
        const strokeDasharray = !isGeneralPointSelected && isGeneralPointPending ? '3,2' : undefined;

        return (
            <polygon
                points={points}
                fill="#7c3aed"
                stroke={stroke}
                strokeWidth={strokeWidth}
                strokeDasharray={strokeDasharray}
                style={{cursor: onSelectGeneralPoint ? 'pointer' : 'default'}}
                onClick={() => onSelectGeneralPoint?.()}
            >
                <title>Procedimento sem dente</title>
            </polygon>
        );
    }

    function quadrantBackground(x: number, y: number, w: number, h: number) {
        return <rect x={x} y={y} width={w} height={h} rx={10} fill="#334155" opacity={0.18} />;
    }

    function quadrantLabel(text: string, x: number, y: number) {
        return (
            <text x={x} y={y} textAnchor="middle" fontSize={17} fontWeight={700} fill="#64748b">
                {text}
            </text>
        );
    }

    return (
        <svg viewBox={`0 0 ${width} ${height}`} width="100%" style={{maxWidth: 760}}>
            {quadrantBackground(leftEdge, upperY - 6, midX - 3 - leftEdge, upperNumbersY - upperY + 12)}
            {quadrantBackground(midX + 3, upperY - 6, rightEdge - (midX + 3), upperNumbersY - upperY + 12)}
            {quadrantBackground(leftEdge, lowerY - 6, midX - 3 - leftEdge, lowerNumbersY - lowerY + 12)}
            {quadrantBackground(midX + 3, lowerY - 6, rightEdge - (midX + 3), lowerNumbersY - lowerY + 12)}

            {quadrantLabel('1', (toothX(0) + toothX(7) + TOOTH_SIZE) / 2, upperY - 12)}
            {quadrantLabel('2', (toothX(8) + toothX(15) + TOOTH_SIZE) / 2, upperY - 12)}
            {quadrantLabel('4', (toothX(0) + toothX(7) + TOOTH_SIZE) / 2, lowerNumbersY + 20)}
            {quadrantLabel('3', (toothX(8) + toothX(15) + TOOTH_SIZE) / 2, lowerNumbersY + 20)}

            {UPPER_TEETH.map((t, i) => renderTooth(t, i, upperY, 'upper'))}
            {LOWER_TEETH.map((t, i) => renderTooth(t, i, lowerY, 'lower'))}

            <line x1={midX} y1={TOP_PAD} x2={midX} y2={height - BOTTOM_PAD} stroke="#475569" strokeWidth={1.5} />
            <line x1={leftEdge} y1={midY} x2={rightEdge} y2={midY} stroke="#475569" strokeWidth={1.5} />

            {implantCurrent !== undefined && implantPointOrder.map(renderImplantPoint)}
            {onSelectGeneralPoint && renderGeneralPoint()}
        </svg>
    );
}

export default Odontogram;

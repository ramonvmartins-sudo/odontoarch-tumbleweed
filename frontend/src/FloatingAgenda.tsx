import {useRef, useState} from 'react';
import Agenda from './Agenda';
import './FloatingAgenda.css';

interface FloatingAgendaProps {
    onClose: () => void;
}

// Painel flutuante com a Agenda embutida, aberto a partir da tela de
// Mensagens para agendar sem perder o chat de vista. De propósito não usa o
// padrão de modal com backdrop (patient-modal-backdrop) usado no resto do
// app — aqui o objetivo é continuar vendo/usando a tela por trás, então é só
// um painel arrastável pelo cabeçalho, sem nada bloqueando o resto da tela.
function FloatingAgenda({onClose}: FloatingAgendaProps) {
    const [position, setPosition] = useState({x: 80, y: 80});
    const dragState = useRef<{startX: number; startY: number; originX: number; originY: number} | null>(null);

    function handleDragStart(e: React.MouseEvent) {
        dragState.current = {startX: e.clientX, startY: e.clientY, originX: position.x, originY: position.y};
        window.addEventListener('mousemove', handleDragMove);
        window.addEventListener('mouseup', handleDragEnd);
    }

    function handleDragMove(e: MouseEvent) {
        if (!dragState.current) return;
        const {startX, startY, originX, originY} = dragState.current;
        setPosition({x: originX + (e.clientX - startX), y: originY + (e.clientY - startY)});
    }

    function handleDragEnd() {
        dragState.current = null;
        window.removeEventListener('mousemove', handleDragMove);
        window.removeEventListener('mouseup', handleDragEnd);
    }

    return (
        <div className="floating-agenda" style={{left: position.x, top: position.y}}>
            <div className="floating-agenda-header" onMouseDown={handleDragStart}>
                <span>Agenda</span>
                <button className="floating-agenda-close" onClick={onClose} title="Fechar">×</button>
            </div>
            <div className="floating-agenda-body">
                <Agenda />
            </div>
        </div>
    );
}

export default FloatingAgenda;

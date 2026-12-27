import {useEffect, useRef, useState} from 'react';
import {patientsApi, Patient} from './lib/patients';
import './PatientPicker.css';

interface PatientPickerProps {
    value: {id: string; name: string} | null;
    onChange: (patient: {id: string; name: string} | null) => void;
}

function PatientPicker({value, onChange}: PatientPickerProps) {
    const [query, setQuery] = useState(value?.name ?? '');
    const [results, setResults] = useState<Patient[]>([]);
    const [open, setOpen] = useState(false);
    const containerRef = useRef<HTMLDivElement>(null);

    useEffect(() => {
        setQuery(value?.name ?? '');
    }, [value?.id]);

    useEffect(() => {
        function handleClickOutside(e: MouseEvent) {
            if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
                setOpen(false);
            }
        }
        document.addEventListener('mousedown', handleClickOutside);
        return () => document.removeEventListener('mousedown', handleClickOutside);
    }, []);

    function handleQueryChange(q: string) {
        setQuery(q);
        onChange(null);
        if (q.trim().length < 2) {
            setResults([]);
            return;
        }
        patientsApi.list(q).then((list) => {
            setResults(list);
            setOpen(true);
        });
    }

    function handleSelect(patient: Patient) {
        onChange({id: patient.id, name: patient.name});
        setQuery(patient.name);
        setOpen(false);
    }

    return (
        <div className="patient-picker" ref={containerRef}>
            <input
                type="text"
                placeholder="Buscar paciente pelo nome..."
                value={query}
                onChange={(e) => handleQueryChange(e.target.value)}
                onFocus={() => results.length > 0 && setOpen(true)}
            />
            {open && results.length > 0 && (
                <ul className="patient-picker-results">
                    {results.map((p) => (
                        <li key={p.id} onClick={() => handleSelect(p)}>
                            {p.name}
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}

export default PatientPicker;

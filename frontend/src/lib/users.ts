import {apiRequest} from './api';

export interface User {
    id: string;
    username: string;
    fullName?: string;
    specialty?: string;
    title?: string;
    cro?: string;
    address?: string;
    phone?: string;
    email?: string;
}

export type UserProfileInput = Pick<User, 'fullName' | 'specialty' | 'title' | 'cro' | 'address' | 'phone' | 'email'>;

export const usersApi = {
    list: () => apiRequest<User[]>('/api/users'),
    create: (username: string, password: string) =>
        apiRequest<User>('/api/users', {method: 'POST', body: JSON.stringify({username, password})}),
    updateProfile: (id: string, profile: UserProfileInput) =>
        apiRequest<User>(`/api/users/${id}`, {method: 'PUT', body: JSON.stringify(profile)}),
    remove: (id: string) => apiRequest<void>(`/api/users/${id}`, {method: 'DELETE'}),
};

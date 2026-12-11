import { HttpClient } from '@angular/common/http';
import { inject, Service } from '@angular/core';
import { Observable } from 'rxjs';

export type Exercise = {
    id: number,
    name: string,
    muscle: string,
    type: string,
    authorId: number,
    isPublic: boolean
}
export type ExerciseRequest = {
    name: string,
    muscle: string,
    type: string,
    isPublic: true
}
const url = "http://localhost:5071/api/exercises";
@Service()
export class ExercisesService {
    http = inject(HttpClient);
    getExercises():Observable<Exercise[]>{
        return this.http.get<Exercise[]>(url);
    }
    addExercise(value: ExerciseRequest):Observable<Object>{
        return this.http.post<Object>(url, value)
    }
}

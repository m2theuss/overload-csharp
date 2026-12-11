import { Component, inject, OnInit, signal } from '@angular/core';
import { ExerciseRequest, ExercisesService } from '../../services/exercises-service';
import { Exercise } from '../../services/exercises-service';
import { FormControl, FormGroup, FormsModule, ReactiveFormsModule } from '@angular/forms';
@Component({
  imports: [FormsModule, ReactiveFormsModule],
  selector: 'app-exercises',
  styleUrl: './exercises.scss',
  templateUrl: './exercises.html',
})
export class Exercises {
  service = inject(ExercisesService);
  exercises = signal<Exercise[]>([]);

  ngOnInit(): void {
    this.getAll()
  }
  getAll(){
    this.service.getExercises().subscribe({
      next: result => this.exercises.set(result)
    });
  }
  addExerciseForm = new FormGroup({
    name: new FormControl(''),
    muscle: new FormControl(''),
    type: new FormControl(''),
  })
  onAdd(){
    this.addExerciseForm.value.muscle;
    const dto: ExerciseRequest = {
      name: this.addExerciseForm.value.name ?? '',
      muscle: this.addExerciseForm.value.muscle ?? '',
      type: this.addExerciseForm.value.type ?? '',
      isPublic: true
    };
    this.service.addExercise(dto).subscribe({
      next: () => this.getAll()
    });
  }
  

}

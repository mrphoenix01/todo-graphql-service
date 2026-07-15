package graph

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/graphql-go/graphql"
)

func NewSchema(db *sql.DB) (graphql.Schema, error) {
	r := &resolver{db: db}

	taskStatus := graphql.NewEnum(graphql.EnumConfig{
		Name: "TaskStatus",
		Values: graphql.EnumValueConfigMap{
			"PENDING":     &graphql.EnumValueConfig{Value: "pending"},
			"IN_PROGRESS": &graphql.EnumValueConfig{Value: "in_progress"},
			"DONE":        &graphql.EnumValueConfig{Value: "done"},
		},
	})

	var userType *graphql.Object
	var taskType *graphql.Object

	userType = graphql.NewObject(graphql.ObjectConfig{
		Name: "User",
		Fields: graphql.FieldsThunk(func() graphql.Fields {
			return graphql.Fields{
				"id": &graphql.Field{
					Type: graphql.NewNonNull(graphql.ID),
					Resolve: func(p graphql.ResolveParams) (any, error) {
						return fmt.Sprint(p.Source.(*User).ID), nil
					},
				},
				"email": &graphql.Field{
					Type: graphql.NewNonNull(graphql.String),
				},
				"name": &graphql.Field{
					Type: graphql.NewNonNull(graphql.String),
				},
				"taskCount": &graphql.Field{
					Type: graphql.NewNonNull(graphql.Int),
					Resolve: func(p graphql.ResolveParams) (any, error) {
						return r.taskCount(p.Context, p.Source.(*User).ID)
					},
				},
				"tasks": &graphql.Field{
					Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(taskType))),
					Args: graphql.FieldConfigArgument{
						"status": &graphql.ArgumentConfig{Type: taskStatus},
					},
					Resolve: func(p graphql.ResolveParams) (any, error) {
						user := p.Source.(*User)
						var status *string
						if value, ok := p.Args["status"].(string); ok {
							status = &value
						}
						return r.tasks(p.Context, status, &user.ID)
					},
				},
			}
		}),
	})

	taskType = graphql.NewObject(graphql.ObjectConfig{
		Name: "Task",
		Fields: graphql.FieldsThunk(func() graphql.Fields {
			return graphql.Fields{
				"id": &graphql.Field{
					Type: graphql.NewNonNull(graphql.ID),
					Resolve: func(p graphql.ResolveParams) (any, error) {
						return fmt.Sprint(p.Source.(*Task).ID), nil
					},
				},
				"user": &graphql.Field{
					Type: graphql.NewNonNull(userType),
					Resolve: func(p graphql.ResolveParams) (any, error) {
						return r.user(p.Context, p.Source.(*Task).UserID)
					},
				},
				"title": &graphql.Field{
					Type: graphql.NewNonNull(graphql.String),
				},
				"description": &graphql.Field{
					Type: graphql.String,
					Resolve: func(p graphql.ResolveParams) (any, error) {
						description := p.Source.(*Task).Description
						if !description.Valid {
							return nil, nil
						}
						return description.String, nil
					},
				},
				"status": &graphql.Field{
					Type: graphql.NewNonNull(taskStatus),
				},
				"dueDate": &graphql.Field{
					Type: graphql.String,
					Resolve: func(p graphql.ResolveParams) (any, error) {
						dueDate := p.Source.(*Task).DueDate
						if !dueDate.Valid {
							return nil, nil
						}
						return dueDate.Time.Format("2006-01-02"), nil
					},
				},
				"tags": &graphql.Field{
					Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
					Resolve: func(p graphql.ResolveParams) (any, error) {
						return r.tags(p.Context, p.Source.(*Task).ID)
					},
				},
			}
		}),
	})

	query := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"user": &graphql.Field{
				Type: userType,
				Args: graphql.FieldConfigArgument{
					"id": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.ID)},
				},
				Resolve: func(p graphql.ResolveParams) (any, error) {
					id, err := parseID(p.Args["id"])
					if err != nil {
						return nil, err
					}
					return r.user(p.Context, id)
				},
			},
			"users": &graphql.Field{
				Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(userType))),
				Resolve: func(p graphql.ResolveParams) (any, error) {
					return r.users(p.Context)
				},
			},
			"task": &graphql.Field{
				Type: taskType,
				Args: graphql.FieldConfigArgument{
					"id": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.ID)},
				},
				Resolve: func(p graphql.ResolveParams) (any, error) {
					id, err := parseID(p.Args["id"])
					if err != nil {
						return nil, err
					}
					return r.task(p.Context, id)
				},
			},
			"tasks": &graphql.Field{
				Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(taskType))),
				Args: graphql.FieldConfigArgument{
					"status": &graphql.ArgumentConfig{Type: taskStatus},
					"userId": &graphql.ArgumentConfig{Type: graphql.ID},
				},
				Resolve: func(p graphql.ResolveParams) (any, error) {
					var status *string
					if value, ok := p.Args["status"].(string); ok {
						status = &value
					}

					var userID *int64
					if value, ok := p.Args["userId"]; ok {
						id, err := parseID(value)
						if err != nil {
							return nil, err
						}
						userID = &id
					}
					return r.tasks(p.Context, status, userID)
				},
			},
		},
	})

	mutation := graphql.NewObject(graphql.ObjectConfig{
		Name: "Mutation",
		Fields: graphql.Fields{
			"createTask": &graphql.Field{
				Type: graphql.NewNonNull(taskType),
				Args: graphql.FieldConfigArgument{
					"userId":      &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.ID)},
					"title":       &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"description": &graphql.ArgumentConfig{Type: graphql.String},
					"dueDate":     &graphql.ArgumentConfig{Type: graphql.String},
					"tags":        &graphql.ArgumentConfig{Type: graphql.NewList(graphql.NewNonNull(graphql.String))},
				},
				Resolve: func(p graphql.ResolveParams) (any, error) {
					userID, err := parseID(p.Args["userId"])
					if err != nil {
						return nil, err
					}

					var description *string
					if value, ok := p.Args["description"].(string); ok {
						description = &value
					}

					var dueDate *time.Time
					if value, ok := p.Args["dueDate"].(string); ok {
						parsed, err := time.Parse("2006-01-02", value)
						if err != nil {
							return nil, fmt.Errorf("dueDate must use YYYY-MM-DD format")
						}
						dueDate = &parsed
					}

					tags := make([]string, 0)
					if values, ok := p.Args["tags"].([]any); ok {
						for _, value := range values {
							tags = append(tags, value.(string))
						}
					}

					return r.createTask(
						p.Context,
						userID,
						p.Args["title"].(string),
						description,
						dueDate,
						tags,
					)
				},
			},
			"updateTaskStatus": &graphql.Field{
				Type: graphql.NewNonNull(taskType),
				Args: graphql.FieldConfigArgument{
					"id":     &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.ID)},
					"status": &graphql.ArgumentConfig{Type: graphql.NewNonNull(taskStatus)},
				},
				Resolve: func(p graphql.ResolveParams) (any, error) {
					id, err := parseID(p.Args["id"])
					if err != nil {
						return nil, err
					}
					return r.updateTaskStatus(p.Context, id, p.Args["status"].(string))
				},
			},
		},
	})

	return graphql.NewSchema(graphql.SchemaConfig{
		Query:    query,
		Mutation: mutation,
	})
}

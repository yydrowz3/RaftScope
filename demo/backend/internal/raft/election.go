package raft

import (
	"context"

	"kvserver-demo/internal/core"
)

func (r *Raft) RequestVote(ctx context.Context, args core.RequestVoteArgs) (core.RequestVoteReply, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	reply := core.RequestVoteReply{Term: r.term}
	if err := r.checkLocked(ctx); err != nil {
		return reply, err
	}
	if args.Term < 0 || args.CandidateID < 0 || args.CandidateID >= core.NodeCount || args.LastLogIndex < 0 || args.LastLogTerm < 0 || args.LastLogTerm > args.Term {
		return reply, ErrInvalidRPC
	}
	if args.Term < r.term {
		return reply, nil
	}
	if args.Term > r.term {
		if err := r.followerLocked(args.Term); err != nil {
			return reply, err
		}
	}
	reply.Term = r.term
	upToDate := args.LastLogTerm > r.termAt(r.last()) || (args.LastLogTerm == r.termAt(r.last()) && args.LastLogIndex >= r.last())
	if (r.votedFor == -1 || r.votedFor == int(args.CandidateID)) && upToDate {
		r.votedFor = int(args.CandidateID)
		if err := r.persistLocked(); err != nil {
			return reply, err
		}
		r.resetElectionLocked()
		reply.VoteGranted = true
	}
	return reply, nil
}

func (r *Raft) voteWorker(id int) {
	defer r.workerDone()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-r.voteWake[id]:
			r.mu.Lock()
			if r.stopped || r.role != core.Candidate {
				r.mu.Unlock()
				continue
			}
			args := core.RequestVoteArgs{Term: r.term, CandidateID: r.id, LastLogIndex: r.last(), LastLogTerm: r.termAt(r.last())}
			r.mu.Unlock()
			ctx, cancel := context.WithTimeout(r.ctx, rpcTimeout)
			reply, err := r.peers[id].RequestVote(ctx, args)
			cancel()
			r.mu.Lock()
			if !r.stopped && err == nil {
				if reply.Term > r.term {
					_ = r.followerLocked(reply.Term)
				} else if r.role == core.Candidate && r.term == args.Term && reply.Term == args.Term && reply.VoteGranted {
					r.votes[id] = true
					count := 0
					for _, voted := range r.votes {
						if voted {
							count++
						}
					}
					if count > core.NodeCount/2 {
						r.leaderLocked()
					}
				}
			}
			r.mu.Unlock()
		}
	}
}
